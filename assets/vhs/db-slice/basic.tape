Hide
Type "cd /tmp/db-slice-demo && source env.sh && export PS1='> ' && $DPSQL -c 'DROP SCHEMA public CASCADE' -c 'CREATE SCHEMA public' && rm -rf slice && export PATH=/tmp/db-slice-demo/bin:$PATH && clear"
Enter

Sleep 1500ms

Show

Sleep 500ms

Set TypingSpeed 50ms
Type "# One database, two tenants"
Enter

Sleep 500ms

Set TypingSpeed 5ms
Type "$Q 'SELECT tenant_id,count(*) FROM events,accounts a WHERE a.id=account_id GROUP BY 1'"
Enter

Sleep 1500ms

Set TypingSpeed 50ms
Type "# Here is how to slice one out"
Enter

Sleep 500ms

Set TypingSpeed 5ms
Type "db-slice export --source=$SRC --table 'tenants:id = 1' --children 2"
Enter

Sleep 5s

Set TypingSpeed 50ms
Type "# A manifest and one Parquet file per table"
Enter

Sleep 500ms

Set TypingSpeed 5ms
Type "ls -1 slice slice/data"
Enter

Sleep 2500ms

Set TypingSpeed 50ms
Type "# Load it into an empty database"
Enter

Sleep 500ms

Set TypingSpeed 5ms
Type "db-slice load --target=$DST --from ./slice"
Enter

Sleep 6s

Set TypingSpeed 50ms
Type "# Only tenant 1 arrived"
Enter

Sleep 500ms

Set TypingSpeed 5ms
Type "$D 'SELECT tenant_id,count(*) FROM events,accounts a WHERE a.id=account_id GROUP BY 1'"
Enter

Sleep 3s
