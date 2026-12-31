package jobs

var All = []any{
	ExpireInactiveWorkers{},
	ExpirePendingPokes{},
	AutoCompleteArrivedLinkUps{},
	CloseGraceConversations{},
	ExpireLinkUpLocations{},
}
