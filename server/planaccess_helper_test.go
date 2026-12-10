package main

import "net/http"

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
