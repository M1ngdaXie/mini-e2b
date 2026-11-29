package api

type ListResponse struct {
	Id    string `json:"id"`
	State string `json:"state"`
}
type CreateResponse struct {
	Id string `json:"id"`
}

type CreateVmReq struct {
	SnapshotId string `json:"snapshot_id"`
	TTL        int    `json:"ttl"`
}
