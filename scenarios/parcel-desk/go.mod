module github.com/Izmno/groundwork-tests/scenarios/parcel-desk

go 1.26

require (
	github.com/Izmno/groundwork v0.0.0-20261129063027-704c0c200a62
	github.com/Izmno/groundwork-tests/harness v0.0.0
	github.com/jackc/pgx/v5 v5.13.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)

replace github.com/Izmno/groundwork-tests/harness => ../../harness
