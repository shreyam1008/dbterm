## What should change?

Start with three tasks. Mark one done and add a fourth. The report should show **one insert, one update and no deletions**. Steps 1–5 work in v0.13.0 Tamor. Step 6 uses the development build to check the same result from two SQLite backups.

## 1. Open a practice database

[Install dbterm](https://dbterm.shreyam1008.com.np/#install), then run `dbterm`. On the Dashboard, press `O` for SQLite. Name the connection **Practice** and enter a new path ending in `dbterm-demo.sqlite` in a writable folder. Use a disposable file: this exercise writes data.

- **v0.13.0 Tamor:** leave **Read-Only Guard** unchecked for this exercise. Check the path, then choose **Save & Connect**. SQLite creates the file when it opens it.
- **Development preview:** uncheck **Open file read-only** for this file. Choose **Save & Connect**, check the resolved path, then select **Create**. Testing the connection alone won't create a file.

Press `Alt+Q` to focus the query editor. Run one statement at a time with `Enter`. Dismiss each success message with `Enter`. Before the next statement, press `Alt+Q` and `Ctrl+L` to select the previous SQL, then replace it. **`Enter` runs the whole editor.**

```sql
CREATE TABLE tasks (id INTEGER PRIMARY KEY, title TEXT NOT NULL, status TEXT NOT NULL);
```

```sql
INSERT INTO tasks VALUES (1, 'Write the guide', 'todo'), (2, 'Check the release', 'todo'), (3, 'Fix the typo', 'done');
```

```sql
SELECT * FROM tasks ORDER BY id;
```

You should see three tasks. `Shift+Enter` adds a new line without running your query. `Ctrl+Space` opens SQL suggestions.

## 2. Get around without reaching for the mouse

Press `Ctrl+F5` to refresh the schema after creating the table. If your terminal intercepts that shortcut, use `Ctrl+P` and choose **Refresh Database Objects and Data**. Use `Alt+T` to focus Tables. Type `tasks`, then press `Enter` to open it. Use `Alt+R` if Results isn't focused.

Open a row with `Enter` and choose a field with `↑` or `↓`. Press `Esc` to return to the grid. In the development preview, `N` inside Row Inspector moves to the same field on the next row. Return to Tables with `Alt+T` and press `Space` on `tasks` to pin it for next time.

`Alt+R` focuses Results; `Alt+Q` takes you back to SQL. If you forget where something lives, `Ctrl+P` searches commands, objects and recent queries. These are the default shortcuts; your saved settings may differ.

## 3. Take a backup

Press `Alt+B` for an instant backup. Set **Save to** to an empty folder using an absolute path, such as `C:\dbterm-demo-backups` on Windows or a folder under your home directory on Linux/macOS. Set **File name** to `before.sqlite3`. Tab to **Create Backup** and press `Enter`.

Wait for **Backup created** and **verified**, then press `Esc`. Keep `before.sqlite3` and its `.dbterm.json` manifest together. The backup contains the three original tasks.

SQLite snapshot backups are built in. PostgreSQL and MySQL backups need their native dump tools installed. For recurring work, `Alt+K` opens Backup Center, where you can create a schedule and configure the background agent. The [backup guide](https://dbterm.shreyam1008.com.np/backup/) covers that setup and restore checks.

## 4. Set a checkpoint

Press `Alt+W` to open Change Profiler, then `N` to create a checkpoint. Replace the suggested name with **Before task update**, keep **Incremental journal**, and choose **Next**. Check that `tasks` is selected (`1/1 tables`), then press `Enter`. Review the prompt and press `Tab` to reach **Start journal**. Confirm with `Enter`. This adds private journal tables and triggers to the disposable database.

The journal records committed writes after Start without copying existing rows. **Snapshot comparison** reads the table instead and installs no source objects. It supports repeated scans with `S`; the journal uses `F` to stop and report.

## 5. Make a change and check it

When Change Profiler shows **1 active**, press `Esc` and `Alt+Q`. Replace the previous SQL with each statement in turn and run it:

```sql
UPDATE tasks SET status = 'done' WHERE id = 1;
```

```sql
INSERT INTO tasks VALUES (4, 'Record the demo', 'todo');
```

Open Change Profiler again with `Alt+W`. Select your checkpoint and press `F` to stop recording and build its report. Open it with `Enter`.

Look for `+1 ~1 -0`. Use `Tab` to focus the row list, select the updated row with the arrow keys, and press `Enter`. Task 1's `status` changed from `todo` to `done`. Task 4 was inserted. Tasks 2 and 3 should be absent from the report.

Stop removes the source journal after saving the report. The report shows what changed, not who made the changes. Keep the backup for recovery.

## 6. Compare two SQLite backups (development preview)

Press `Esc` until you're back in the workspace. After the journal has stopped, repeat step 3 in the same folder with the new name `after.sqlite3`. Both Tamor and the development build can create these files.

With the **development build**, press `Alt+W` → `B`, enter the full paths in **Before** and **After**, leave **Age key file** empty for these unencrypted backups, then choose **Compare**. The saved report should match the checkpoint. You can also run this from the backup folder:

```sh
dbterm backup compare --rows before.sqlite3 after.sqlite3
```

Expect three JSON lines: a summary and two changed rows. Only `status` changed on task 1. This comparison reads the two files without restoring either one. The CLI discards its temporary report when it exits.

[See the backup comparison screenshots](https://dbterm.shreyam1008.com.np/backup/#tour-compare-backups) · [Read the full guide](https://dbterm.shreyam1008.com.np/guide/)
