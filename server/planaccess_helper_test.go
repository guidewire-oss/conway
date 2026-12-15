package main

import (
	"context"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// refusalAt is the status a plan route answers to the identities the older
// specs try in turn: the first is a stranger to the plan, who is told nothing
// about it (specs/042-plan-sharing.md:349); the others are the owner signed
// in the wrong way, who is told why.
func refusalAt(i int) int {
	if i == 0 {
		return http.StatusNotFound
	}
	return http.StatusForbidden
}

// storedAccount gives a signed-in fixture the account row that owner-only
// changes read a person's current roles from, and returns a way to change
// those roles afterwards, as an administrator editing the account would
// (specs/042-plan-sharing.md:774).
func storedAccount(sub string, roles ...string) func(roles ...string) {
	GinkgoHelper()
	pool, err := pgxpool.New(context.Background(), os.Getenv("CONWAY_TEST_DATABASE_URL"))
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(pool.Close)
	set := func(roles ...string) {
		GinkgoHelper()
		primary := "player"
		if len(roles) > 0 {
			primary = roles[0]
		}
		if roles == nil {
			roles = []string{}
		}
		_, err := pool.Exec(context.Background(), `INSERT INTO accounts(username,display,role,roles,salt,hash,expires_at,created_at)
			VALUES($1,'Stored role fixture',$2,$3,'salt','hash',0,1)
			ON CONFLICT(username) DO UPDATE SET role=EXCLUDED.role, roles=EXCLUDED.roles`, sub, primary, roles)
		Expect(err).NotTo(HaveOccurred())
	}
	set(roles...)
	DeferCleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM accounts WHERE username=$1`, sub) })
	return set
}
