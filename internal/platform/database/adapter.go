package database

type Adapter interface {
	Open() error
	Close() error
}
