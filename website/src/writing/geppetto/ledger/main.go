package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hybridgroup/yzma/pkg/llama"
	"github.com/hybridgroup/yzma/pkg/message"
	"github.com/hybridgroup/yzma/pkg/template"
)

const (
	addr        = "127.0.0.1:8081"
	contextSize = 8192
	maxTokens   = 64
)

const instructions = "Write a git commit message for the diff. " +
	"Use the imperative mood and at most 72 characters. " +
	"Reply with the message only."

var errTooLong = errors.New("diff does not fit in the context")

type commitRequest struct {
	Diff string `json:"diff"`
}

type commitResponse struct {
	Message string `json:"message"`
}

type streamEvent struct {
	Text string `json:"text"`
}

type doneEvent struct {
	PromptTokens     int   `json:"prompt_tokens"`
	CompletionTokens int   `json:"completion_tokens"`
	TTFTMS           int64 `json:"ttft_ms"`
	TotalMS          int64 `json:"total_ms"`
}

// snip: engine

type engine struct {
	model    llama.Model
	ctx      llama.Context
	vocab    llama.Vocab
	template string
}

func loadEngine(modelPath string) (*engine, error) {
	if err := llama.Load(os.Getenv("YZMA_LIB")); err != nil {
		return nil, fmt.Errorf("load llama.cpp: %w", err)
	}
	llama.LogSet(llama.LogSilent())
	if err := llama.Init(); err != nil {
		return nil, fmt.Errorf("init llama.cpp: %w", err)
	}

	modelParams := llama.ModelDefaultParams()
	modelParams.NGpuLayers = -1
	model, err := llama.ModelLoadFromFile(modelPath, modelParams)
	if err != nil {
		return nil, fmt.Errorf("load model: %w", err)
	}

	ctxParams := llama.ContextDefaultParams()
	ctxParams.NCtx = contextSize
	ctxParams.NBatch = contextSize
	ctxParams.NThreads = int32(runtime.NumCPU())
	ctxParams.NThreadsBatch = int32(runtime.NumCPU())
	ctx, err := llama.InitFromModel(model, ctxParams)
	if err != nil {
		return nil, fmt.Errorf("create context: %w", err)
	}

	return &engine{
		model:    model,
		ctx:      ctx,
		vocab:    llama.ModelGetVocab(model),
		template: llama.ModelChatTemplate(model, ""),
	}, nil
}

// endsnip: engine

// snip: template

func (e *engine) prompt(diff string) (string, error) {
	messages := []message.Message{
		message.Chat{Role: "system", Content: instructions},
		message.Chat{Role: "user", Content: diff},
	}
	opts := template.DefaultOptions()
	opts.EnableThinking = false
	return template.ApplyWithOptions(e.template, messages, true, opts)
}

// endsnip: template

// snip: loop

func (e *engine) generate(ctx context.Context, diff string, emit func(string) error) (int, int, error) {
	prompt, err := e.prompt(diff)
	if err != nil {
		return 0, 0, err
	}
	tokens := llama.Tokenize(e.vocab, prompt, true, true)
	if len(tokens) == 0 {
		return 0, 0, errors.New("prompt tokenized to nothing")
	}
	if len(tokens) > contextSize-maxTokens {
		return 0, 0, errTooLong
	}

	memory, err := llama.GetMemory(e.ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("context memory: %w", err)
	}
	if err := llama.MemoryClear(memory, true); err != nil {
		return 0, 0, fmt.Errorf("clear context: %w", err)
	}
	if _, err := llama.Decode(e.ctx, llama.BatchGetOne(tokens)); err != nil {
		return 0, 0, fmt.Errorf("decode prompt: %w", err)
	}

	sampler := llama.SamplerChainInit(llama.SamplerChainDefaultParams())
	defer llama.SamplerFree(sampler)
	llama.SamplerChainAdd(sampler, llama.SamplerInitGreedy())

	piece := make([]byte, 256)
	var pending []byte
	completionTokens := 0
	for completionTokens < maxTokens {
		if err := ctx.Err(); err != nil {
			return len(tokens), completionTokens, err
		}
		token := llama.SamplerSample(sampler, e.ctx, -1)
		completionTokens++
		if llama.VocabIsEOG(e.vocab, token) {
			break
		}

		n := llama.TokenToPiece(e.vocab, token, piece, 0, false)
		if n < 0 {
			return len(tokens), completionTokens, fmt.Errorf("token %d has no piece", token)
		}
		pending = append(pending, piece[:n]...)
		if whole := completePrefix(pending); whole > 0 {
			if err := emit(string(pending[:whole])); err != nil {
				return len(tokens), completionTokens, err
			}
			pending = pending[whole:]
		}
		if _, err := llama.Decode(e.ctx, llama.BatchGetOne([]llama.Token{token})); err != nil {
			return len(tokens), completionTokens, fmt.Errorf("decode token: %w", err)
		}
	}
	if len(pending) > 0 {
		if err := emit(string(pending)); err != nil {
			return len(tokens), completionTokens, err
		}
	}
	return len(tokens), completionTokens, nil
}

// endsnip: loop

// snip: gate

const queueWait = time.Second

var slot = make(chan struct{}, 1)

func enter(w http.ResponseWriter, r *http.Request) bool {
	timer := time.NewTimer(queueWait)
	defer timer.Stop()

	select {
	case slot <- struct{}{}:
		return true
	case <-r.Context().Done():
		return false
	case <-timer.C:
		w.Header().Set("Retry-After", "1")
		http.Error(w, "busy: a commit is already running", http.StatusTooManyRequests)
		return false
	}
}

// endsnip: gate

// snip: ledger

type ledger struct {
	mu               sync.Mutex
	commits          int
	promptTokens     int
	completionTokens int
	ttftMS           int64
	totalMS          int64
}

type summary struct {
	Commits          int   `json:"commits"`
	PromptTokens     int   `json:"prompt_tokens"`
	CompletionTokens int   `json:"completion_tokens"`
	AvgTTFTMS        int64 `json:"avg_ttft_ms"`
	AvgTotalMS       int64 `json:"avg_total_ms"`
}

func (l *ledger) record(prompt, completion int, ttft, total time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.commits++
	l.promptTokens += prompt
	l.completionTokens += completion
	l.ttftMS += ttft.Milliseconds()
	l.totalMS += total.Milliseconds()
}

func (l *ledger) snapshot() summary {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := summary{
		Commits:          l.commits,
		PromptTokens:     l.promptTokens,
		CompletionTokens: l.completionTokens,
	}
	if l.commits > 0 {
		out.AvgTTFTMS = l.ttftMS / int64(l.commits)
		out.AvgTotalMS = l.totalMS / int64(l.commits)
	}
	return out
}

var meter ledger

func handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(meter.snapshot())
}

// endsnip: ledger

// completePrefix returns the length of the longest leading sequence of whole
// UTF-8 runes. A token can end in the middle of a rune, so its tail stays
// pending until the next token completes it.
func completePrefix(b []byte) int {
	whole := 0
	for i := 0; i < len(b); {
		if !utf8.FullRune(b[i:]) {
			break
		}
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			whole = i
			continue
		}
		i += size
		whole = i
	}
	return whole
}

// snip: handler

func handleCommit(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req commitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `body must be {"diff": "..."}`, http.StatusBadRequest)
		return
	}
	if req.Diff == "" {
		http.Error(w, "diff is required", http.StatusBadRequest)
		return
	}

	if !enter(w, r) {
		return
	}
	defer func() { <-slot }()

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	var first time.Duration
	promptTokens, completionTokens, err := eng.generate(r.Context(), req.Diff, func(piece string) error {
		event, err := json.Marshal(streamEvent{Text: piece})
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", event); err != nil {
			return err
		}
		flusher.Flush()
		if first == 0 {
			first = time.Since(start)
		}
		return nil
	})
	if err != nil {
		if r.Context().Err() != nil {
			log.Printf("client left: prompt=%d sampled=%d", promptTokens, completionTokens)
			return
		}
		log.Printf("commit: %v", err)
		return
	}

	total := time.Since(start)
	meter.record(promptTokens, completionTokens, first, total)
	log.Printf("commit prompt=%d completion=%d ttft_ms=%d total_ms=%d",
		promptTokens, completionTokens, first.Milliseconds(), total.Milliseconds())

	receipt, _ := json.Marshal(doneEvent{
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		TTFTMS:           first.Milliseconds(),
		TotalMS:          total.Milliseconds(),
	})
	fmt.Fprintf(w, "data: %s\n\n", receipt)
	fmt.Fprint(w, "data: [DONE]\n\n")
	flusher.Flush()
}

// endsnip: handler

var eng *engine

func main() {
	modelPath := os.Getenv("GEPPETTO_MODEL")
	if modelPath == "" {
		log.Fatal("GEPPETTO_MODEL is not set")
	}
	var err error
	eng, err = loadEngine(modelPath)
	if err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("POST /v1/commit", handleCommit)
	http.HandleFunc("GET /stats", handleStats)
	log.Printf("Geppetto listening on http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
