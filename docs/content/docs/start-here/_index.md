---
title: "Start Here"
weight: 10
---

# Start Here

Get up and running with `csvtrace`, `mailtrace`, and `icaltrace` in a few minutes using small, reproducible fixtures.

## 1. Install or Build from Source

PIMTrace requires Go `1.25.3` or newer when building from source:

```bash
git clone https://github.com/arran4/pimtrace.git
cd pimtrace
mkdir -p bin
go build -o bin/csvtrace ./cmd/csvtrace
go build -o bin/mailtrace ./cmd/mailtrace
go build -o bin/icaltrace ./cmd/icaltrace
```

Pre-built binaries are also published on [GitHub Releases](https://github.com/arran4/pimtrace/releases).

## 2. Create Minimal Fixtures

### CSV (`expenses.csv`)

```csv
Date,Category,Amount
2026-01-10,Food,25
2026-01-11,Transport,45
2026-01-12,Food,15
```

### Mail (`inbox.mbox`)

```text
From alice@example.com Mon Jan 12 09:00:00 2026
From: alice@example.com
To: team@example.com
Subject: Weekly Notes
Date: Mon, 12 Jan 2026 09:00:00 +0000

First message body.

From bob@example.com Mon Jan 12 10:00:00 2026
From: bob@example.com
To: team@example.com
Subject: Release Checklist
Date: Mon, 12 Jan 2026 10:00:00 +0000

Second message body.
```

### iCalendar (`calendar.ics`)

```text
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Example//Schedule//EN
BEGIN:VEVENT
UID:evt-1
SUMMARY:Team Standup
DTSTART:20260112T090000Z
DTEND:20260112T093000Z
END:VEVENT
BEGIN:VEVENT
UID:evt-2
SUMMARY:Lunch Break
DTSTART:20260112T120000Z
DTEND:20260112T130000Z
END:VEVENT
END:VCALENDAR
```

## 3. Run Your First Commands

On `main`, supply `-parser basic`, `-input-type`, and `-output-type` explicitly (or inspect available values with `-input-type list` / `-output-type list`):

```bash
./bin/csvtrace -input expenses.csv -input-type csv -parser basic -output-type table \
  filter c.Category eq .Food into table c.Date c.Amount
```

Example output:

```text
+------------+--------+
|    DATE    | AMOUNT |
+------------+--------+
| 2026-01-10 |     25 |
| 2026-01-12 |     15 |
+------------+--------+
```

Summarize mail senders:

```bash
./bin/mailtrace -input inbox.mbox -input-type mbox -parser basic -output-type table \
  into summary h.From calculate f.count
```

Filter calendar events to CSV for shell pipelines:

```bash
./bin/icaltrace -input calendar.ics -input-type ical -parser basic -output-type csv \
  filter p.SUMMARY contains .Standup into table p.DTSTART p.SUMMARY
```

Output:

```text
DTSTART,SUMMARY
20260112T090000Z,Team Standup
```
