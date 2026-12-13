package api

import "time"

type ListResponse struct {
	Id         string    `json:"id"`
	IP         string    `json:"ip"`
	ExpireTime time.Time `json:"exp"`
	State      string    `json:"state"`
}
type CreateResponse struct {
	Id string `json:"id"`
}

type CreateVmReq struct {
	SnapshotId string `json:"snapshot_id"`
	TTL        int    `json:"ttl"`
}
