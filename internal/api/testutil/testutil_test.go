package testutil

import "testing"

func TestDatabaseNameFromURL_PostgresURL(t *testing.T) {
	name, err := databaseNameFromURL("postgres://postgres:postgres@localhost:5432/noveldb_test?sslmode=disable")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if name != "noveldb_test" {
		t.Fatalf("expected noveldb_test, got %q", name)
	}
}

func TestDatabaseNameFromURL_DSN(t *testing.T) {
	name, err := databaseNameFromURL("host=localhost port=5432 user=postgres password=postgres dbname=noveldb_test sslmode=disable")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if name != "noveldb_test" {
		t.Fatalf("expected noveldb_test, got %q", name)
	}
}

func TestDatabaseNameFromURL_MissingName(t *testing.T) {
	_, err := databaseNameFromURL("host=localhost port=5432 user=postgres sslmode=disable")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
