package ai

import "context"

type Repository interface {
	LoadJobs(context.Context, string) ([]Job, error)
	LoadJobPage(context.Context, string, JobQuery) (*JobPage, error)
	LoadJob(context.Context, string, string) (*Job, error)
	LoadRequestedJob(context.Context, string, string) (*Job, error)
}

type JobQuery struct {
	RequestID, RequestKey, Status, Capability, Tool string
	Page, PageSize                                  int
}

type JobPage struct {
	Items          []Job
	Total          int
	Page, PageSize int
}
