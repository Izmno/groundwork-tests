module github.com/Izmno/groundwork-tests/scenarios/ledger-relay

go 1.26.0

require (
	github.com/Izmno/groundwork-tests/harness v0.0.0
	github.com/jackc/pgx/v5 v5.13.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	golang.org/x/text v0.42.0 // indirect
)

replace github.com/Izmno/groundwork-tests/harness => ../../harness
