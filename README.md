# Session costs

Our drivers charge their cars at stations run by other companies, called charge point operators (CPOs). This service tracks what we owe those CPOs each month. It speaks OCPI 2.2.1, the open standard for exchanging charging data.

## How it works

- Each CPO calls us with its own credentials token. A CPO has one `country_code` and `party_id`.
- A session starts as `ACTIVE` and ends as `COMPLETED`. Its `kwh` and `total_cost` grow on the way. `COMPLETED` is final: CPOs do not change a session after that.
- When a session completes, its cost goes into the report for the month it **started** in (UTC).
- Once finance files a month, its report never changes. Costs that arrive later are recorded beside it as late costs.

## What to expect from CPOs

- They send the same update again if they do not get a `1xxx` OCPI `status_code` back, or if the connection drops. OCPI advises against resending, but our CPOs do it.
- Updates can arrive late, sometimes days after the session, and out of order.
- `last_updated` is when the CPO last changed the session.

## Code

| File | What it holds |
| --- | --- |
| `ocpi.go` | Session fields we use (a subset of OCPI), validation, response format |
| `store.go` | In-memory stand-in for the database: sessions, month reports, transactions |
| `sessions.go` | `PUT /ocpi/emsp/2.2.1/sessions/{country_code}/{party_id}/{session_id}`, where CPOs push session updates |
| `server.go` | Authentication and routes |

## Run

Needs Go 1.18 or later, and nothing else.

```
go test ./...
go run .        # listens on :8080
```

All tokens in this repository are made up.
