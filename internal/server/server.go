package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/M1ngdaXie/mini-e2b/internal/config"
	"github.com/M1ngdaXie/mini-e2b/internal/fc"
	"github.com/M1ngdaXie/mini-e2b/internal/network"
	"github.com/M1ngdaXie/mini-e2b/internal/proxy"
)

/*
POST   /vms                    创建并启动，返回 {"id": "..."}
GET    /vms                    列出所有 VM
GET    /vms/{id}               查看一个
PATCH  /vms/{id}/state         暂停 / 恢复
POST   /vms/{id}/snapshots     打快照
DELETE /vms/{id}               停止
*/

// 每种操作最多等多久，统一在这里定，fc 包只负责把 ctx 往下传
const (
	bootTimeout     = 10 * time.Second
	snapshotTimeout = 60 * time.Second
	stateTimeout    = 5 * time.Second
	defaultTTL      = 300
)

var globalIndex = 0

type ListResponse struct {
	Id    string `json:"id"`
	State string `json:"state"`
}
type CreateResponse struct {
	Id string `json:"id"`
}
type Server struct {
	Addr       string
	Handler    http.Handler
	vms        *smap
	httpServer *http.Server
	wg         *sync.WaitGroup
	cfg        config.Config
	pool       *network.Pool
}
type CreateVmReq struct {
	SnapshotId string `json:"snapshot_id"`
	TTL        int    `json:"ttl"`
}

func NewServer(addr string, handler http.Handler, cfg config.Config, poolNumber int) *Server {
	pool := network.NewPool(poolNumber)
	s := &Server{
		Addr:    addr,
		Handler: handler,
		vms:     NewSmap(),
		httpServer: &http.Server{
			Addr:    addr,
			Handler: handler,
		},
		wg:   &sync.WaitGroup{},
		cfg:  cfg,
		pool: pool,
	}
	vmProxy, err := proxy.NewProxy(func(id string) (ip string, ok bool) {
		vm, ok := s.vms.Get(id)
		if !ok {
			return "", false
		}
		return vm.IP, true
	})
	if err != nil {
		log.Printf("error starting proxy in server : %v", err)
		return nil
	}
	mux := http.NewServeMux()
	mux.Handle("/vms/{id}/proxy/{port}/{path...}", vmProxy)
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("pong"))
	})
	mux.HandleFunc("GET /vms", s.handleListVms)
	mux.HandleFunc("POST /vms", s.handleCreateVm)
	mux.HandleFunc("DELETE /vms/{id}", s.handleDeleteVm)
	mux.HandleFunc("PATCH /vms/{id}/state/pause", s.handleVmPause)
	mux.HandleFunc("PATCH /vms/{id}/state/resume", s.handleVmResume)
	mux.HandleFunc("PUT /vms/{id}/snapshot/create", s.handleSnapshotCreate)

	s.Handler = mux
	s.httpServer.Handler = s.Handler
	return s
}

func (s *Server) Start() error {
	return s.httpServer.ListenAndServe()
}

func (s *Server) handleListVms(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	vms := s.vms.List()
	resp := make([]ListResponse, 0, len(vms))
	for _, vm := range vms {
		resp = append(resp, ListResponse{
			Id:    vm.SandboxID,
			State: "Starting",
		})
	}
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
func (s *Server) handleCreateVm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req CreateVmReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.TTL <= 0 {
		req.TTL = defaultTTL
	}
	vmstart := time.Now()
	index, err := s.pool.Acquire()
	if err != nil {
		if errors.Is(err, network.ErrPoolEmpty) {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	vm, err := fc.NewVM(s.cfg, index)

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	elapsed := time.Since(vmstart)
	log.Printf("It takes %v to create a vm", elapsed)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			if err := s.pool.Release(index); err != nil {
				log.Printf("error from releasing the index : %v", err)
				return
			}
			log.Printf("Index release sucess index : %d", index)
		}()
		ttltimer := time.NewTimer(time.Duration(req.TTL) * time.Second)
		defer ttltimer.Stop()
		select {
		case <-vm.Done():

		case <-ttltimer.C:
			vm.Stop()
			if err != nil {
				log.Printf("Error stopping VM: %v", err)
			}
			<-vm.Done()
			log.Printf("vm successfully closed after %d s\n", req.TTL)
		}
		err := vm.ExitErr()
		if err != nil {
			log.Printf("Exit error from handleCreateVm: %v", err)
		}
		log.Printf("HandleCreateVm started the stoping process")
		cleanupErr := vm.Cleanup()
		if cleanupErr != nil {
			log.Printf("Error stopping VM : %v", cleanupErr)
		}
		s.vms.Remove(vm.SandboxID)
	}()
	if req.SnapshotId != "" {
		id := req.SnapshotId
		if _, err := os.Stat(s.cfg.SnapshotDir + id); err != nil {
			http.Error(w, "Snapshot does not exist", http.StatusNotFound)
			return
		}
		loadsnapshot := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), snapshotTimeout)
		defer cancel()
		err := vm.LoadSnapshot(ctx, id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			err := vm.Stop()
			if err != nil {
				log.Printf("Error stopping VM: %v", err)
			}
			return
		}
		elapse := time.Since(loadsnapshot)
		log.Printf("It takes %v to restore one snapshot of an vm", elapse)
	} else {
		log.Printf("Booting new VM")
		bootvm := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), bootTimeout)
		defer cancel()
		err = vm.Boot(ctx, s.cfg)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			log.Printf("Error Creating VM, stopping")
			stopErr := vm.Stop()
			if stopErr != nil {
				log.Printf("Error Stopping VM: %v", stopErr)
			}
			return
		}
		elapsed := time.Since(bootvm)
		log.Printf("It takes %v to boot a vm", elapsed)
	}
	s.vms.Add(vm)

	resp := CreateResponse{
		Id: vm.SandboxID,
	}
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleDeleteVm(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	vm, ok := s.vms.Get(id)
	if !ok {
		http.Error(w, "VM not found", http.StatusNotFound)
		return
	}
	log.Printf("HandleDeleteVm started the stoping process")
	err := vm.Stop()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	//wait for Close channel to be closed, then remove the VM from the store
	<-vm.Done()
	s.vms.Remove(id)
	w.Write([]byte("VM is Really gone"))
}

func (s *Server) HandleShutdown(ctx context.Context) error {
	err := s.httpServer.Shutdown(ctx)
	if err != nil {
		log.Printf("Error shutting down HTTP server: %v", err)
		return err
	}
	vmslist := s.vms.List()
	for _, vm := range vmslist {
		vm.Stop()
		<-vm.Done()
		log.Printf("VM stopped: %v", vm.SandboxID)
		s.vms.Remove(vm.SandboxID)
	}
	log.Printf("Signal sent to all VMs, waiting for WaitGroup to finish")
	s.wg.Wait()
	return nil
}

func (s *Server) handleVmPause(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	vm, ok := s.vms.Get(id)
	if !ok {
		http.Error(w, "VM not found", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), stateTimeout)
	defer cancel()
	err := vm.PauseVm(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Write([]byte("VM paused"))
}

func (s *Server) handleVmResume(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	vm, ok := s.vms.Get(id)
	if !ok {
		http.Error(w, "VM not found", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), stateTimeout)
	defer cancel()
	err := vm.ResumeVm(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Write([]byte("VM resumed"))
}

func (s *Server) handleSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	vm, ok := s.vms.Get(id)
	if !ok {
		http.Error(w, "VM not found", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), snapshotTimeout)
	defer cancel()
	err := vm.CreateSnapshot(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Write([]byte("Snapshot created"))
}
