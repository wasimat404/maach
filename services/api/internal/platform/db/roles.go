package db

import (
	"context"
	_ "embed" // the role scripts are compiled in
	"fmt"

	"github.com/jackc/pgx/v5"
)

// RolesSQL creates the roles the application connects as and gives them the
// session settings it relies on. It is run once per database server.
//
//go:embed sql/roles.sql
var RolesSQL string

// GrantsSQL says what those roles may do in one database. It is run in each
// database the application uses, after its first migration.
//
//go:embed sql/grants.sql
var GrantsSQL string

// Grant runs GrantsSQL on a connection to the database it is for.
func Grant(ctx context.Context, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, GrantsSQL); err != nil {
		return fmt.Errorf("db: grant the application's roles their privileges: %w", err)
	}
	return nil
}

// Roles the application connects as, as RolesSQL names them.
const (
	AppRole    = "maach_app"
	BrowseRole = "maach_browse"
)

// ApplyRoles creates the application's roles on the server conn is connected
// to and, if the database conn is in has been migrated, grants them their
// privileges there. passwords, by role name, are set where given; a role
// without one keeps whatever way of signing in it had.
//
// It may be run any number of times.
func ApplyRoles(ctx context.Context, conn *pgx.Conn, passwords map[string]string) (granted bool, err error) {
	if _, err := conn.Exec(ctx, RolesSQL); err != nil {
		return false, fmt.Errorf("db: create the application's roles: %w", err)
	}
	for _, role := range []string{AppRole, BrowseRole} {
		password := passwords[role]
		if password == "" {
			continue
		}
		// ALTER ROLE takes no parameters, so the statement is built by the
		// server's own quoting and then run.
		var statement string
		if err := conn.QueryRow(ctx, `SELECT format('ALTER ROLE %I PASSWORD %L', $1::text, $2::text)`, role, password).Scan(&statement); err != nil {
			return false, fmt.Errorf("db: set the password of %s: %w", role, err)
		}
		if _, err := conn.Exec(ctx, statement); err != nil {
			return false, fmt.Errorf("db: set the password of %s: %w", role, err)
		}
	}
	var migrated bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('public.goose_db_version') IS NOT NULL`).Scan(&migrated); err != nil {
		return false, fmt.Errorf("db: look for the schema: %w", err)
	}
	if !migrated {
		return false, nil
	}
	return true, Grant(ctx, conn)
}
