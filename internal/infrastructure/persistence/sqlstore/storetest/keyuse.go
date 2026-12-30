package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// KeyStore is a Store that also keeps what the calls about keys need.
type KeyStore interface {
	Store
	Keys() keyuse.Store
}

// KeyUse runs the service for keys on stores made by open, which are empty.
func KeyUse(t *testing.T, open func(t *testing.T) KeyStore) {
	for name, fn := range map[string]func(*keyWorld){
		"FillPlanAndReport":         keyFill,
		"Submitted":                 keySubmitted,
		"Passkey":                   keyPasskey,
		"FiveNamesWait":             keyFiveNames,
		"TenOfAComputerWait":        keyTenOfAComputer,
		"AComputerWaitsAfterNos":    keyComputerWaits,
		"FillEnds":                  keyFillEnds,
		"Codes":                     keyCodes,
		"OnceFromAskToEnd":          keyOnce,
		"ForATime":                  keyForATime,
		"WhatOnceRefuses":           keyOnceRefuses,
		"StartsNeedALiveRequest":    keyStartsNeedLive,
		"Reports":                   keyReports,
		"ReportsAfterRemoval":       keyReportsAfterRemoval,
		"StartLimit":                keyStartLimit,
		"MoreThanAHundredStarts":    keyManyStarts,
		"LongCommandsAreCut":        keyLongCommands,
		"ReadingTakesNoLock":        keyGrantsWithoutLock,
		"OneNameAtATime":            keyBusy,
		"Grants":                    keyGrants,
		"OverIsOver":                keyOverIsOver,
		"Pairing":                   keyPairing,
		"PairingRefused":            keyPairingRefused,
		"RemovedForGood":            keyRemovedForGood,
		"AskingWithoutASession":     keyWithoutSession,
		"LateApprovals":             keyLateApprovals,
		"OtherWords":                keyNoMatch,
		"PairedWithOtherWords":      keyOtherWords,
		"AUsedKeyStops":             keyUsedStops,
		"BlockAndRemoveEndRequests": keyBlockAndRemove,
		"RemovedRowsSayNothing":     keyRemovedRows,
		"RemovedComputer":           keyRemovedComputer,
		"WaitsAfterNoAnswer":        keyWaits,
		"SessionEnds":               keySessionEnded,
		"AskedAgain":                keyAskedAgain,
		"AskRefused":                keyAskRefused,
		"NobodyPolls":               keyNobodyPolls,
		"TimeIsReadUnderTheLock":    keyTimeUnderLock,
		"OtherAccounts":             keyOtherAccounts,
		"SignedStatements":          keyStatements,
		"ManyRequests":              keyManyRequests,
		"LongCommandsEndTheList":    keyLongList,
		"RunningStaysListed":        keyRunningStaysListed,
		"PushOnlyForNewRequests":    keyPush,
		"SignedOutGivesNothing":     keySignedOutGivesNothing,
		"SignOutStopsAUsedKey":      keySignOutStopsUsed,
		"RaceOfSignOut":             keyRaceOfSignOut,
		"RaceOfAnswers":             keyRaceOfAnswers,
		"RaceOfEverything":          keyRaceOfEverything,
		"RaceOfAsksForOneName":      keyRaceOfAsks,
		"RaceOfChecks":              keyRaceOfChecks,
		"RaceOfStopAndStart":        keyRaceOfStopAndStart,
		"RaceOfTwoStarts":           keyRaceOfStarts,
		"RaceOfRemovalAndReports":   keyRaceOfRemoval,
	} {
		t.Run(name, func(t *testing.T) { fn(newKeyWorld(t, open(t))) })
	}
}
