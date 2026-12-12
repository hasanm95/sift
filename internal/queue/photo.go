package queue

type ProcessPhotoArgs struct{ 
	PhotoID int64 `json:"photo_id"` 
}

func (ProcessPhotoArgs) Kind() string { 
	return "process_photo" 
}