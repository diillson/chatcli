/*
 * ChatCLI - Scheduler: the built-in delivery sinks
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Package sink holds the places a job's result can go besides a chat:
 *
 *   file:<path>              a file: JSON lines, CSV, one JSON document or
 *                            text, by the file's extension
 *   http://… https://…       an HTTP API: the record is POSTed as JSON
 *   sqlite:<path>[#table]    a relational database: one row per result
 *   redis://… rediss://…     a key-value store: a list, a stream, a
 *                            channel or a key
 *
 * Importing the package registers them. None of them needs a dependency
 * the module did not already have: Redis is spoken directly, its
 * protocol being a few lines.
 */
package sink

import "github.com/diillson/chatcli/cli/scheduler"

func init() {
	scheduler.RegisterSink(File{})
	scheduler.RegisterSink(HTTP{})
	scheduler.RegisterSink(SQLite{})
	scheduler.RegisterSink(Redis{})
}
