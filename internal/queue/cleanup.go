package queue

type PhotoCleanupArgs struct{}

func (PhotoCleanupArgs) Kind() string { return "photo_cleanup" }
