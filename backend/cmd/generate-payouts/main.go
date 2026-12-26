package main

import (
	"bufio"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"time"
)

func main() {
	const rows = 500_000
	recipients := []string{"alice", "bob", "shopkart"}
	run := time.Now().Unix() // makes refs unique for each file
	now := time.Now().UTC()

	w := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(w, "external_ref,recipient_account_id,amount_cents,updated_at")

	for i := range rows {
		n, ts := i, now
		amount := fmt.Sprint(1 + rand.IntN(100))
		date := ""

		switch p := rand.IntN(100); {
		case p == 0: // malformed: bad amount
			amount = "abc"
		case p == 1: // malformed: bad date
			date = "yesterday"
		case p < 4: // duplicate ref
			n = rand.IntN(i + 1)
		case p < 6: // stale: earlier ref, older timestamp
			n, ts = rand.IntN(i+1), now.Add(-24*time.Hour)
		}
		if date == "" {
			date = ts.Format(time.RFC3339)
		}
		fmt.Fprintf(w, "p%d-%d,%s,%s,%s\n", run, n, recipients[rand.IntN(len(recipients))], amount, date)
	}

	if err := w.Flush(); err != nil {
		log.Fatal(err)
	}
}
