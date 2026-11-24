package store

import "database/sql"

type Store interface {
	DB() *sql.DB
	Close() error
}
