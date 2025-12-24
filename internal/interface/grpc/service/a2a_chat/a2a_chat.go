package a2a_chat

import (
	"context"
	"log/slog"

	pb "demo/api/generated/demo/v1"
	"demo/internal/infra/a2a/go_host/multiagent"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Service struct {
	pb.UnimplementedA2AServiceServer
	hostAgent *multiagent.HostAgent
	logger    *slog.Logger
}

func NewService(logger *slog.Logger) (*Service, error) {
	// 初始化 Host Agent
	host, err := multiagent.NewHostAgentFromEnv()
	if err != nil {
		return nil, err
	}

	return &Service{
		hostAgent: host,
		logger:    logger,
	}, nil
}

func (s *Service) RegisterAgent(ctx context.Context, req *pb.RegisterAgentRequest) (*pb.RegisterAgentResponse, error) {
	if s.hostAgent == nil {
		return nil, status.Error(codes.Internal, "HostAgent not initialized")
	}

	err := s.hostAgent.RegisterAgent(req.Url)
	if err != nil {
		s.logger.WarnContext(ctx, "Failed to register agent", slog.String("url", req.Url), slog.String("error", err.Error()))
		return &pb.RegisterAgentResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &pb.RegisterAgentResponse{
		Success: true,
		Message: "Agent registered successfully",
	}, nil
}

func (s *Service) ListAgents(ctx context.Context, req *pb.ListAgentsRequest) (*pb.ListAgentsResponse, error) {
	if s.hostAgent == nil {
		return nil, status.Error(codes.Internal, "HostAgent not initialized")
	}

	manager := s.hostAgent.GetRemoteManager()
	agents := manager.ListAgents()

	pbAgents := make([]*pb.ListAgentsResponse_AgentInfo, len(agents))
	for i, a := range agents {
		pbAgents[i] = &pb.ListAgentsResponse_AgentInfo{
			Name:        a.Name,
			Description: a.Description,
			Url:         a.URL,
			Streaming:   a.Streaming,
		}
	}

	return &pb.ListAgentsResponse{
		Agents: pbAgents,
	}, nil
}

func (s *Service) RemoveAgent(ctx context.Context, req *pb.RemoveAgentRequest) (*pb.RemoveAgentResponse, error) {
	if s.hostAgent == nil {
		return nil, status.Error(codes.Internal, "HostAgent not initialized")
	}

	manager := s.hostAgent.GetRemoteManager()
	err := manager.RemoveAgent(req.Name)
	if err != nil {
		s.logger.WarnContext(ctx, "Failed to remove agent", slog.String("name", req.Name), slog.String("error", err.Error()))
		return &pb.RemoveAgentResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &pb.RemoveAgentResponse{
		Success: true,
		Message: "Agent removed successfully",
	}, nil
}

func (s *Service) Chat(ctx context.Context, req *pb.ChatRequest) (*pb.ChatResponse, error) {
	if s.hostAgent == nil {
		return nil, status.Error(codes.Internal, "HostAgent not initialized")
	}

	// 简单的参数校验
	if req.SessionId == "" {
		return nil, status.Error(codes.InvalidArgument, "Session ID is required")
	}

	reply, err := s.hostAgent.ProcessMessage(ctx, req.Content, req.SessionId)
	if err != nil {
		s.logger.ErrorContext(ctx, "Chat processing error", slog.String("session_id", req.SessionId), slog.String("error", err.Error()))
		return nil, status.Errorf(codes.Internal, "Chat error: %v", err)
	}

	return &pb.ChatResponse{
		Reply: reply,
	}, nil
}
