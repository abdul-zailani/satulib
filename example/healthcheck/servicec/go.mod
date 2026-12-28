module servicec

go 1.26.11

require (
	github.com/go-sql-driver/mysql v1.11.0
	github.com/opannapo/statulib v0.0.0
)

require filippo.io/edwards25519 v1.2.0 // indirect

replace github.com/opannapo/statulib => ./../../../lib
