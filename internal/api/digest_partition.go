package api

import (
	"sort"
	"time"
)

type ackInfo struct {
	UserName    string
	AckedAt     time.Time
	Disposition string // "acknowledged" | "not_applicable"
}

func ackKey(signalType, signalID string) string {
	return signalType + ":" + signalID
}

// partitionSignals splits signals into unacked and acked. An acknowledged
// ticket re-surfaces as unacked once its updatedAt passes the ack time (new
// activity means new information); a permanently dismissed ticket
// (disposition "not_applicable") never re-surfaces.
func partitionSignals(signals []DigestSignal, acks map[string]ackInfo) (unacked, acked []DigestSignal) {
	unacked = []DigestSignal{}
	acked = []DigestSignal{}
	for _, s := range signals {
		info, isAcked := acks[ackKey(s.Type, s.ID)]
		if isAcked && s.Type == SignalTypeTicket &&
			info.Disposition != "not_applicable" && s.updatedAt.After(info.AckedAt) {
			isAcked = false
		}
		if isAcked {
			s.AckedBy = info.UserName
			ackedAt := info.AckedAt
			s.AckedAt = &ackedAt
			s.Disposition = info.Disposition
			acked = append(acked, s)
		} else {
			unacked = append(unacked, s)
		}
	}
	sort.Slice(acked, func(i, j int) bool {
		return acked[i].AckedAt.After(*acked[j].AckedAt)
	})
	return unacked, acked
}

// groupByAccount buckets signals per company, sorted by worst severity
// then most recent signal; signals within a card sort newest first.
func groupByAccount(signals []DigestSignal) []DigestAccount {
	byCompany := map[string]*DigestAccount{}
	order := []string{}
	for _, s := range signals {
		acct, ok := byCompany[s.CompanyID]
		if !ok {
			acct = &DigestAccount{CompanyID: s.CompanyID, CompanyName: s.CompanyName, Signals: []DigestSignal{}}
			byCompany[s.CompanyID] = acct
			order = append(order, s.CompanyID)
		}
		acct.Signals = append(acct.Signals, s)
	}

	accounts := make([]DigestAccount, 0, len(order))
	for _, id := range order {
		acct := byCompany[id]
		sort.Slice(acct.Signals, func(i, j int) bool {
			return acct.Signals[i].OccurredAt.After(acct.Signals[j].OccurredAt)
		})
		worst := "elevated"
		for _, s := range acct.Signals {
			if severityRank(s.Severity) > severityRank(worst) {
				worst = s.Severity
			}
		}
		acct.WorstSeverity = worst
		accounts = append(accounts, *acct)
	}

	// Every account has at least one signal (created on first append) and signals are already sorted newest-first, so Signals[0] is safe and is the most-recent.
	sort.Slice(accounts, func(i, j int) bool {
		ri, rj := severityRank(accounts[i].WorstSeverity), severityRank(accounts[j].WorstSeverity)
		if ri != rj {
			return ri > rj
		}
		return accounts[i].Signals[0].OccurredAt.After(accounts[j].Signals[0].OccurredAt)
	})
	return accounts
}
