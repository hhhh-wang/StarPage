package cms

type CompetitionView struct {
	Activity    Activity                   `json:"activity"`
	Submission  *ActivitySubmission        `json:"submission,omitempty"`
	Leaderboard []ActivityLeaderboardEntry `json:"leaderboard"`
}
