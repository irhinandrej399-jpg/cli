package server

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	audit "testovoe/internal/audit"
	"testovoe/pkg/logger"
	pb "testovoe/pkg/proto"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

type GRPCServer struct {
	pb.UnimplementedConfigAuditServer
	auditor *audit.Auditor
	log     *slog.Logger
}

func NewGRPCServer(log *slog.Logger, audit *audit.Auditor) *GRPCServer {
	return &GRPCServer{
		auditor: audit,
		log:     log,
	}
}

func (s *GRPCServer) Audit(ctx context.Context, req *pb.AuditRequest) (*pb.AuditResponse, error) {
	s.log.Info("audit request received",
		"content_size", len(req.Content),
	)

	issues, err := s.auditor.AuditBytes([]byte(req.Content))
	if err != nil {
		s.log.Error("audit failed",
			"err", err,
			"content_size", len(req.Content),
		)
		return nil, err
	}

	resp := &pb.AuditResponse{
		Issues:      make([]*pb.Issue, 0, len(issues)),
		TotalIssues: int32(len(issues)),
	}

	for _, i := range issues {
		resp.Issues = append(resp.Issues, &pb.Issue{
			RuleId:         i.RuleID,
			Severity:       string(i.Severity),
			Title:          i.Title,
			Description:    i.Description,
			Recommendation: i.Recommendation,
			Path:           i.Path,
		})
	}

	s.log.Info("audit completed",
		"issues_count", len(issues),
	)

	return resp, nil
}

func RunGRPC(addr string) error {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	log := logger.New(slog.LevelInfo)
	s := grpc.NewServer()

	grpcServer := NewGRPCServer(log, audit.NewAuditor())
	pb.RegisterConfigAuditServer(s, grpcServer)

	reflection.Register(s)

	grpcServer.log.Info("gRPC server starting",
		"addr", lis.Addr().String(),
	)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := s.Serve(lis); err != nil {
			grpcServer.log.Error("gRPC server error",
				"err", err,
			)
		}
	}()

	<-stop

	grpcServer.log.Info("shutdown signal received")

	done := make(chan struct{})

	go func() {
		s.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
		grpcServer.log.Info("gRPC server stopped gracefully")
	case <-time.After(5 * time.Second):
		grpcServer.log.Warn("forced stop after timeout")
		s.Stop()
	}

	return nil
}
