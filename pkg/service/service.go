// Package service provides domain logic and project lifecycle operations.
package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"imeca/pkg/repository"
	"imeca/pkg/schema"
)

const (
	defaultMaxScale      = 100.0
	defaultMatrixSize    = 3
	defaultExpertName    = "Expert 1"
	defaultExpertWeight  = 1.0
	defaultAttackerName  = "Attacker 1"
	defaultTargetName    = "Target 1"
	defaultMaxNameLength = 255

	defaultExpertID   = "exp_1"
	defaultAttackerID = "atk_1"
	defaultTargetID   = "tgt_1"

	formatProjectID        = "proj_%d_%x"
	formatExpertID         = "exp_%d_%x"
	formatAttackerID       = "atk_%d_%x"
	formatTargetID         = "tgt_%d_%x"
	formatIntrusionModeID  = "im_%d_%x"
	formatEffectID         = "eff_%d_%x"
	formatMappingID        = "map_%d_%x"
	formatCountermeasureID = "cm_%d_%x"
	formatCMIntrusionMapID = "cm_im_%d_%x"
	formatCMEffectMapID    = "cm_em_%d_%x"

	errMappingNotFound          = "mapping not found"
	errProjectNameEmpty         = "project name cannot be empty"
	errExpertNameEmpty          = "expert name cannot be empty"
	errAttackerNameEmpty        = "attacker name cannot be empty"
	errTargetNameEmpty          = "target name cannot be empty"
	errIntrusionModeNameEmpty   = "intrusion mode name cannot be empty"
	errEffectNameEmpty          = "effect name cannot be empty"
	errCountermeasureNameEmpty  = "countermeasure name cannot be empty"
	errNameInvalidUTF8          = "name contains invalid utf-8 characters"
	errNameTooLong              = "name exceeds maximum length"
	errNameControlChars         = "name contains control characters"
	errMaxScaleMustBePositive   = "maximum scoring scale must be greater than zero"
	errMatrixSizeTooSmall       = "matrix dimension must be at least 2x2"
	errCannotRemoveLastExpert   = "cannot remove the last expert"
	errExpertNotFound           = "expert not found"
	errCannotRemoveLastAttacker = "cannot remove the last attacker"
	errAttackerNotFound         = "attacker not found"
	errCannotRemoveLastTarget   = "cannot remove the last target"
	errTargetNotFound           = "target not found"
	errIntrusionModeNotFound    = "intrusion mode not found"
	errEffectNotFound           = "effect not found"
	errCountermeasureNotFound   = "countermeasure not found"
	errAlreadyExistsMsg         = "already_exists"
)

// ErrAlreadyExists indicates that an entity or mapping already exists.
var ErrAlreadyExists = errors.New(errAlreadyExistsMsg)

// Service coordinates domain operations and project state.
type Service struct {
	repo repository.ProjectRepository
}

// NewService initializes a project repository and constructs a new Service instance.
func NewService(dbPath ...string) (*Service, error) {
	repo, errRepo := repository.NewProjectRepository(dbPath...)
	if errRepo != nil {
		return nil, errRepo
	}
	return &Service{
		repo: repo,
	}, nil
}

// Repository returns the underlying project repository.
func (s *Service) Repository() repository.ProjectRepository {
	return s.repo
}

// Close releases persistent resources held by the service layer.
func (s *Service) Close() error {
	if s.repo != nil {
		return s.repo.Close()
	}
	return nil
}

// CreateProject initializes a new project with default configuration and saves it.
func (s *Service) CreateProject(ctx context.Context, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errProjectNameEmpty)
	if errName != nil {
		return nil, errName
	}
	projects, errProjects := s.repo.ListProjects(ctx)
	if errProjects != nil {
		return nil, errProjects
	}
	if hasDuplicateName(projects, validName, "", func(p *schema.Project) string {
		if p == nil {
			return ""
		}
		return p.Name
	}, nil) {
		return nil, ErrAlreadyExists
	}

	for attempts := 0; attempts < 10; attempts++ {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		id := fmt.Sprintf(formatProjectID, time.Now().Unix(), b)

		exists, err := s.repo.ProjectExists(ctx, id)
		if err != nil {
			return nil, err
		}
		if exists {
			continue
		}

		now := time.Now()
		proj := &schema.Project{
			ID:         id,
			Name:       validName,
			MaxScale:   defaultMaxScale,
			MatrixSize: defaultMatrixSize,
			Experts: []schema.Expert{
				{
					ID:     defaultExpertID,
					Name:   defaultExpertName,
					Weight: defaultExpertWeight,
				},
			},
			Attackers: []schema.Attacker{
				{
					ID:   defaultAttackerID,
					Name: defaultAttackerName,
				},
			},
			Targets: []schema.Target{
				{
					ID:   defaultTargetID,
					Name: defaultTargetName,
				},
			},
			IntrusionModes:                  []schema.IntrusionMode{},
			Effects:                         []schema.Effect{},
			IntrusionEffectMappings:         []schema.IntrusionEffectMapping{},
			Countermeasures:                 []schema.Countermeasure{},
			CountermeasureIntrusionMappings: []schema.CountermeasureIntrusionMapping{},
			CountermeasureEffectMappings:    []schema.CountermeasureEffectMapping{},
			CreatedAt:                       now,
			UpdatedAt:                       now,
		}

		if err := s.repo.CreateProject(ctx, proj); err != nil {
			return nil, err
		}

		return proj, nil
	}

	return nil, ErrAlreadyExists
}

// GetProject retrieves a project by ID.
func (s *Service) GetProject(ctx context.Context, id string) (*schema.Project, error) {
	return s.repo.GetProject(ctx, id)
}

// ListProjects retrieves all existing projects.
func (s *Service) ListProjects(ctx context.Context) ([]*schema.Project, error) {
	return s.repo.ListProjects(ctx)
}

// DeleteProject permanently removes a project.
func (s *Service) DeleteProject(ctx context.Context, id string) error {
	return s.repo.DeleteProject(ctx, id)
}

// UpdateProjectName updates the name of an existing project.
func (s *Service) UpdateProjectName(ctx context.Context, id string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errProjectNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	projects, errProjects := s.repo.ListProjects(ctx)
	if errProjects != nil {
		return nil, errProjects
	}
	if hasDuplicateName(projects, validName, id, func(p *schema.Project) string {
		if p == nil {
			return ""
		}
		return p.Name
	}, func(p *schema.Project) string {
		if p == nil {
			return ""
		}
		return p.ID
	}) {
		return nil, ErrAlreadyExists
	}
	proj.Name = validName
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// SetMaxScale updates the maximum scoring scale (y) and proportionally rescales existing scores.
func (s *Service) SetMaxScale(ctx context.Context, projID string, scale float64) (*schema.Project, error) {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, errors.New(errMaxScaleMustBePositive)
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if proj.MaxScale > 0 && proj.MaxScale != scale {
		ratio := scale / proj.MaxScale
		for i := range proj.IntrusionModes {
			rescaleScores(proj.IntrusionModes[i].Probabilities, ratio, scale)
		}
		for i := range proj.Effects {
			rescaleScores(proj.Effects[i].Severities, ratio, scale)
		}
		for i := range proj.CountermeasureIntrusionMappings {
			rescaleScores(proj.CountermeasureIntrusionMappings[i].PostProbabilities, ratio, scale)
		}
		for i := range proj.CountermeasureEffectMappings {
			rescaleScores(proj.CountermeasureEffectMappings[i].PostSeverities, ratio, scale)
		}
	}
	proj.MaxScale = scale
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

func rescaleScores(scores map[string]map[string]float64, ratio float64, maxScale float64) {
	for k1, inner := range scores {
		for k2, sc := range inner {
			if math.IsNaN(sc) || sc <= 0 {
				scores[k1][k2] = 0
				continue
			}
			rescaled := math.Round(sc*ratio*100) / 100
			if rescaled > maxScale {
				rescaled = maxScale
			} else if rescaled < 0 {
				rescaled = 0
			}
			scores[k1][k2] = rescaled
		}
	}
}

// SetMatrixSize updates the criticality matrix size (z x z).
func (s *Service) SetMatrixSize(ctx context.Context, projID string, size int) (*schema.Project, error) {
	if size <= 1 {
		return nil, errors.New(errMatrixSizeTooSmall)
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.MatrixSize = size
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// AddExpert adds a new expert to the project.
func (s *Service) AddExpert(ctx context.Context, projID string, name string, weight float64) (*schema.Project, error) {
	validName, errName := validateName(name, errExpertNameEmpty)
	if errName != nil {
		return nil, errName
	}
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 {
		weight = defaultExpertWeight
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}

	expertID, errID := generateEntityID(formatExpertID)
	if errID != nil {
		return nil, errID
	}
	proj.Experts = append(proj.Experts, schema.Expert{
		ID:     expertID,
		Name:   validName,
		Weight: weight,
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// EditExpert updates expert details.
func (s *Service) EditExpert(ctx context.Context, projID string, expertID string, name string, weight float64) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}

	var validName string
	if strings.TrimSpace(name) != "" {
		v, errName := validateName(name, errExpertNameEmpty)
		if errName != nil {
			return nil, errName
		}
		validName = v
	}

	found := false
	for i, exp := range proj.Experts {
		if exp.ID == expertID {
			if validName != "" {
				proj.Experts[i].Name = validName
			}
			if !math.IsNaN(weight) && !math.IsInf(weight, 0) && weight >= 0 {
				proj.Experts[i].Weight = weight
			}
			found = true
			break
		}
	}

	if !found {
		return nil, errors.New(errExpertNotFound)
	}

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveExpert removes an expert from the project.
func (s *Service) RemoveExpert(ctx context.Context, projID string, expertID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.Experts, func(e schema.Expert) bool { return e.ID == expertID })
	if idx == -1 {
		return nil, errors.New(errExpertNotFound)
	}
	if len(proj.Experts) <= 1 {
		return nil, errors.New(errCannotRemoveLastExpert)
	}

	proj.Experts = slices.Delete(proj.Experts, idx, idx+1)
	removeExpertScores(proj, expertID)

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearExperts resets expert list to single default Expert 1.
func (s *Service) ClearExperts(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	oldExperts := proj.Experts
	proj.Experts = []schema.Expert{
		{
			ID:     defaultExpertID,
			Name:   defaultExpertName,
			Weight: defaultExpertWeight,
		},
	}
	for _, exp := range oldExperts {
		if exp.ID != defaultExpertID {
			removeExpertScores(proj, exp.ID)
		}
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

func removeExpertScores(proj *schema.Project, expertID string) {
	for i := range proj.IntrusionModes {
		for _, scores := range proj.IntrusionModes[i].Probabilities {
			delete(scores, expertID)
		}
	}
	for i := range proj.Effects {
		for _, scores := range proj.Effects[i].Severities {
			delete(scores, expertID)
		}
	}
	for i := range proj.CountermeasureIntrusionMappings {
		for _, scores := range proj.CountermeasureIntrusionMappings[i].PostProbabilities {
			delete(scores, expertID)
		}
	}
	for i := range proj.CountermeasureEffectMappings {
		for _, scores := range proj.CountermeasureEffectMappings[i].PostSeverities {
			delete(scores, expertID)
		}
	}
}

// AddAttacker adds a new threat attacker.
func (s *Service) AddAttacker(ctx context.Context, projID string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errAttackerNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}

	attackerID, errID := generateEntityID(formatAttackerID)
	if errID != nil {
		return nil, errID
	}
	proj.Attackers = append(proj.Attackers, schema.Attacker{
		ID:   attackerID,
		Name: validName,
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// EditAttacker updates attacker name.
func (s *Service) EditAttacker(ctx context.Context, projID string, attackerID string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errAttackerNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	found := false
	for i, atk := range proj.Attackers {
		if atk.ID == attackerID {
			proj.Attackers[i].Name = validName
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errAttackerNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveAttacker removes an attacker from the project.
func (s *Service) RemoveAttacker(ctx context.Context, projID string, attackerID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.Attackers, func(a schema.Attacker) bool { return a.ID == attackerID })
	if idx == -1 {
		return nil, errors.New(errAttackerNotFound)
	}
	if len(proj.Attackers) <= 1 {
		return nil, errors.New(errCannotRemoveLastAttacker)
	}

	proj.Attackers = slices.Delete(proj.Attackers, idx, idx+1)
	removeAttackerScores(proj, attackerID)

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearAttackers resets attacker list to single default Attacker 1.
func (s *Service) ClearAttackers(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	oldAttackers := proj.Attackers
	proj.Attackers = []schema.Attacker{
		{
			ID:   defaultAttackerID,
			Name: defaultAttackerName,
		},
	}
	for _, atk := range oldAttackers {
		if atk.ID != defaultAttackerID {
			removeAttackerScores(proj, atk.ID)
		}
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

func removeAttackerScores(proj *schema.Project, attackerID string) {
	for i := range proj.IntrusionModes {
		delete(proj.IntrusionModes[i].Probabilities, attackerID)
	}
	for i := range proj.CountermeasureIntrusionMappings {
		delete(proj.CountermeasureIntrusionMappings[i].PostProbabilities, attackerID)
	}
}

// AddTarget adds a new target.
func (s *Service) AddTarget(ctx context.Context, projID string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errTargetNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}

	targetID, errID := generateEntityID(formatTargetID)
	if errID != nil {
		return nil, errID
	}
	proj.Targets = append(proj.Targets, schema.Target{
		ID:   targetID,
		Name: validName,
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// EditTarget updates target name.
func (s *Service) EditTarget(ctx context.Context, projID string, targetID string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errTargetNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	found := false
	for i, tgt := range proj.Targets {
		if tgt.ID == targetID {
			proj.Targets[i].Name = validName
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errTargetNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveTarget removes a target from the project.
func (s *Service) RemoveTarget(ctx context.Context, projID string, targetID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.Targets, func(t schema.Target) bool { return t.ID == targetID })
	if idx == -1 {
		return nil, errors.New(errTargetNotFound)
	}
	if len(proj.Targets) <= 1 {
		return nil, errors.New(errCannotRemoveLastTarget)
	}

	proj.Targets = slices.Delete(proj.Targets, idx, idx+1)
	removeTargetScores(proj, targetID)

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearTargets resets target list to single default Target 1.
func (s *Service) ClearTargets(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	oldTargets := proj.Targets
	proj.Targets = []schema.Target{
		{
			ID:   defaultTargetID,
			Name: defaultTargetName,
		},
	}
	for _, tgt := range oldTargets {
		if tgt.ID != defaultTargetID {
			removeTargetScores(proj, tgt.ID)
		}
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

func removeTargetScores(proj *schema.Project, targetID string) {
	for i := range proj.Effects {
		delete(proj.Effects[i].Severities, targetID)
	}
	for i := range proj.CountermeasureEffectMappings {
		delete(proj.CountermeasureEffectMappings[i].PostSeverities, targetID)
	}
}

// AddIntrusionMode adds an intrusion mode.
func (s *Service) AddIntrusionMode(ctx context.Context, projID string, mode schema.IntrusionMode) (*schema.Project, error) {
	validName, errName := validateName(mode.Name, errIntrusionModeNameEmpty)
	if errName != nil {
		return nil, errName
	}
	mode.Name = validName
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if hasDuplicateName(proj.IntrusionModes, mode.Name, "", func(m schema.IntrusionMode) string { return m.Name }, nil) {
		return nil, ErrAlreadyExists
	}
	if mode.ID == "" {
		id, errID := generateEntityID(formatIntrusionModeID)
		if errID != nil {
			return nil, errID
		}
		mode.ID = id
	} else if slices.ContainsFunc(proj.IntrusionModes, func(m schema.IntrusionMode) bool { return m.ID == mode.ID }) {
		return nil, ErrAlreadyExists
	}
	proj.IntrusionModes = append(proj.IntrusionModes, mode)
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// UpdateIntrusionMode updates an existing intrusion mode.
func (s *Service) UpdateIntrusionMode(ctx context.Context, projID string, mode schema.IntrusionMode) (*schema.Project, error) {
	validName, errName := validateName(mode.Name, errIntrusionModeNameEmpty)
	if errName != nil {
		return nil, errName
	}
	mode.Name = validName
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if hasDuplicateName(proj.IntrusionModes, mode.Name, mode.ID, func(m schema.IntrusionMode) string { return m.Name }, func(m schema.IntrusionMode) string { return m.ID }) {
		return nil, ErrAlreadyExists
	}
	found := false
	for i, m := range proj.IntrusionModes {
		if m.ID == mode.ID {
			proj.IntrusionModes[i] = mode
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errIntrusionModeNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveIntrusionMode deletes an intrusion mode and cleans up its linked mappings.
func (s *Service) RemoveIntrusionMode(ctx context.Context, projID string, modeID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.IntrusionModes, func(m schema.IntrusionMode) bool { return m.ID == modeID })
	if idx == -1 {
		return nil, errors.New(errIntrusionModeNotFound)
	}

	proj.IntrusionModes = slices.Delete(proj.IntrusionModes, idx, idx+1)
	proj.IntrusionEffectMappings = slices.DeleteFunc(proj.IntrusionEffectMappings, func(mp schema.IntrusionEffectMapping) bool {
		return mp.IntrusionModeID == modeID
	})
	proj.CountermeasureIntrusionMappings = slices.DeleteFunc(proj.CountermeasureIntrusionMappings, func(mp schema.CountermeasureIntrusionMapping) bool {
		return mp.IntrusionModeID == modeID
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearIntrusionModes clears all intrusion modes and their linked mappings.
func (s *Service) ClearIntrusionModes(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.IntrusionModes = []schema.IntrusionMode{}
	proj.IntrusionEffectMappings = []schema.IntrusionEffectMapping{}
	proj.CountermeasureIntrusionMappings = []schema.CountermeasureIntrusionMapping{}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// AddEffect adds an effect.
func (s *Service) AddEffect(ctx context.Context, projID string, effect schema.Effect) (*schema.Project, error) {
	validName, errName := validateName(effect.Name, errEffectNameEmpty)
	if errName != nil {
		return nil, errName
	}
	effect.Name = validName
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if hasDuplicateName(proj.Effects, effect.Name, "", func(e schema.Effect) string { return e.Name }, nil) {
		return nil, ErrAlreadyExists
	}
	if effect.ID == "" {
		id, errID := generateEntityID(formatEffectID)
		if errID != nil {
			return nil, errID
		}
		effect.ID = id
	} else if slices.ContainsFunc(proj.Effects, func(e schema.Effect) bool { return e.ID == effect.ID }) {
		return nil, ErrAlreadyExists
	}
	proj.Effects = append(proj.Effects, effect)
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// UpdateEffect updates an effect.
func (s *Service) UpdateEffect(ctx context.Context, projID string, effect schema.Effect) (*schema.Project, error) {
	validName, errName := validateName(effect.Name, errEffectNameEmpty)
	if errName != nil {
		return nil, errName
	}
	effect.Name = validName
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if hasDuplicateName(proj.Effects, effect.Name, effect.ID, func(e schema.Effect) string { return e.Name }, func(e schema.Effect) string { return e.ID }) {
		return nil, ErrAlreadyExists
	}
	found := false
	for i, e := range proj.Effects {
		if e.ID == effect.ID {
			proj.Effects[i] = effect
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errEffectNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveEffect deletes an effect and cleans up its linked mappings.
func (s *Service) RemoveEffect(ctx context.Context, projID string, effectID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.Effects, func(e schema.Effect) bool { return e.ID == effectID })
	if idx == -1 {
		return nil, errors.New(errEffectNotFound)
	}

	proj.Effects = slices.Delete(proj.Effects, idx, idx+1)
	proj.IntrusionEffectMappings = slices.DeleteFunc(proj.IntrusionEffectMappings, func(mp schema.IntrusionEffectMapping) bool {
		return mp.EffectID == effectID
	})
	proj.CountermeasureEffectMappings = slices.DeleteFunc(proj.CountermeasureEffectMappings, func(mp schema.CountermeasureEffectMapping) bool {
		return mp.EffectID == effectID
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearEffects clears all effects and their linked mappings.
func (s *Service) ClearEffects(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.Effects = []schema.Effect{}
	proj.IntrusionEffectMappings = []schema.IntrusionEffectMapping{}
	proj.CountermeasureEffectMappings = []schema.CountermeasureEffectMapping{}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// AddMapping creates a link between an intrusion mode and an effect.
func (s *Service) AddMapping(ctx context.Context, projID string, modeID string, effectID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(proj.IntrusionModes, func(m schema.IntrusionMode) bool { return m.ID == modeID }) {
		return nil, errors.New(errIntrusionModeNotFound)
	}
	if !slices.ContainsFunc(proj.Effects, func(e schema.Effect) bool { return e.ID == effectID }) {
		return nil, errors.New(errEffectNotFound)
	}
	if hasMappingPair(proj.IntrusionEffectMappings, modeID, effectID, func(m schema.IntrusionEffectMapping) (string, string) { return m.IntrusionModeID, m.EffectID }) {
		return nil, ErrAlreadyExists
	}
	mapID, errID := generateEntityID(formatMappingID)
	if errID != nil {
		return nil, errID
	}
	proj.IntrusionEffectMappings = append(proj.IntrusionEffectMappings, schema.IntrusionEffectMapping{
		ID:              mapID,
		IntrusionModeID: modeID,
		EffectID:        effectID,
	})
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveMapping deletes a specific intrusion-effect link.
func (s *Service) RemoveMapping(ctx context.Context, projID string, mappingID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.IntrusionEffectMappings, func(mp schema.IntrusionEffectMapping) bool { return mp.ID == mappingID })
	if idx == -1 {
		return nil, errors.New(errMappingNotFound)
	}

	proj.IntrusionEffectMappings = slices.Delete(proj.IntrusionEffectMappings, idx, idx+1)
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearMappings removes all intrusion-effect links.
func (s *Service) ClearMappings(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.IntrusionEffectMappings = []schema.IntrusionEffectMapping{}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// AddCountermeasure adds a countermeasure safeguard to the project.
func (s *Service) AddCountermeasure(ctx context.Context, projID string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errCountermeasureNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if hasDuplicateName(proj.Countermeasures, validName, "", func(c schema.Countermeasure) string { return c.Name }, nil) {
		return nil, ErrAlreadyExists
	}

	cmID, errID := generateEntityID(formatCountermeasureID)
	if errID != nil {
		return nil, errID
	}
	proj.Countermeasures = append(proj.Countermeasures, schema.Countermeasure{
		ID:   cmID,
		Name: validName,
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// EditCountermeasure updates countermeasure name.
func (s *Service) EditCountermeasure(ctx context.Context, projID string, cmID string, name string) (*schema.Project, error) {
	validName, errName := validateName(name, errCountermeasureNameEmpty)
	if errName != nil {
		return nil, errName
	}
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if hasDuplicateName(proj.Countermeasures, validName, cmID, func(c schema.Countermeasure) string { return c.Name }, func(c schema.Countermeasure) string { return c.ID }) {
		return nil, ErrAlreadyExists
	}
	found := false
	for i, cm := range proj.Countermeasures {
		if cm.ID == cmID {
			proj.Countermeasures[i].Name = validName
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errCountermeasureNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveCountermeasure deletes a countermeasure and all its linked mappings.
func (s *Service) RemoveCountermeasure(ctx context.Context, projID string, cmID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.Countermeasures, func(cm schema.Countermeasure) bool { return cm.ID == cmID })
	if idx == -1 {
		return nil, errors.New(errCountermeasureNotFound)
	}

	proj.Countermeasures = slices.Delete(proj.Countermeasures, idx, idx+1)
	proj.CountermeasureIntrusionMappings = slices.DeleteFunc(proj.CountermeasureIntrusionMappings, func(mp schema.CountermeasureIntrusionMapping) bool {
		return mp.CountermeasureID == cmID
	})
	proj.CountermeasureEffectMappings = slices.DeleteFunc(proj.CountermeasureEffectMappings, func(mp schema.CountermeasureEffectMapping) bool {
		return mp.CountermeasureID == cmID
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearCountermeasures resets all countermeasures and their mappings.
func (s *Service) ClearCountermeasures(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.Countermeasures = []schema.Countermeasure{}
	proj.CountermeasureIntrusionMappings = []schema.CountermeasureIntrusionMapping{}
	proj.CountermeasureEffectMappings = []schema.CountermeasureEffectMapping{}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// AddCountermeasureIntrusionMapping links a countermeasure to an intrusion mode.
func (s *Service) AddCountermeasureIntrusionMapping(ctx context.Context, projID string, cmID string, modeID string, postProbs map[string]map[string]float64) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(proj.Countermeasures, func(c schema.Countermeasure) bool { return c.ID == cmID }) {
		return nil, errors.New(errCountermeasureNotFound)
	}
	if !slices.ContainsFunc(proj.IntrusionModes, func(m schema.IntrusionMode) bool { return m.ID == modeID }) {
		return nil, errors.New(errIntrusionModeNotFound)
	}
	if hasMappingPair(proj.CountermeasureIntrusionMappings, cmID, modeID, func(m schema.CountermeasureIntrusionMapping) (string, string) {
		return m.CountermeasureID, m.IntrusionModeID
	}) {
		return nil, ErrAlreadyExists
	}

	mapID, errID := generateEntityID(formatCMIntrusionMapID)
	if errID != nil {
		return nil, errID
	}
	proj.CountermeasureIntrusionMappings = append(proj.CountermeasureIntrusionMappings, schema.CountermeasureIntrusionMapping{
		ID:                mapID,
		CountermeasureID:  cmID,
		IntrusionModeID:   modeID,
		PostProbabilities: postProbs,
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveCountermeasureIntrusionMapping removes an intrusion mode mapping.
func (s *Service) RemoveCountermeasureIntrusionMapping(ctx context.Context, projID string, mapID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.CountermeasureIntrusionMappings, func(mp schema.CountermeasureIntrusionMapping) bool { return mp.ID == mapID })
	if idx == -1 {
		return nil, errors.New(errMappingNotFound)
	}

	proj.CountermeasureIntrusionMappings = slices.Delete(proj.CountermeasureIntrusionMappings, idx, idx+1)
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearCountermeasureIntrusionMappings removes all intrusion mode mappings.
func (s *Service) ClearCountermeasureIntrusionMappings(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.CountermeasureIntrusionMappings = []schema.CountermeasureIntrusionMapping{}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// AddCountermeasureEffectMapping links a countermeasure to an effect.
func (s *Service) AddCountermeasureEffectMapping(ctx context.Context, projID string, cmID string, effectID string, postSeverities map[string]map[string]float64) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(proj.Countermeasures, func(c schema.Countermeasure) bool { return c.ID == cmID }) {
		return nil, errors.New(errCountermeasureNotFound)
	}
	if !slices.ContainsFunc(proj.Effects, func(e schema.Effect) bool { return e.ID == effectID }) {
		return nil, errors.New(errEffectNotFound)
	}
	if hasMappingPair(proj.CountermeasureEffectMappings, cmID, effectID, func(m schema.CountermeasureEffectMapping) (string, string) { return m.CountermeasureID, m.EffectID }) {
		return nil, ErrAlreadyExists
	}

	mapID, errID := generateEntityID(formatCMEffectMapID)
	if errID != nil {
		return nil, errID
	}
	proj.CountermeasureEffectMappings = append(proj.CountermeasureEffectMappings, schema.CountermeasureEffectMapping{
		ID:               mapID,
		CountermeasureID: cmID,
		EffectID:         effectID,
		PostSeverities:   postSeverities,
	})

	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// RemoveCountermeasureEffectMapping removes an effect mapping.
func (s *Service) RemoveCountermeasureEffectMapping(ctx context.Context, projID string, mapID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(proj.CountermeasureEffectMappings, func(mp schema.CountermeasureEffectMapping) bool { return mp.ID == mapID })
	if idx == -1 {
		return nil, errors.New(errMappingNotFound)
	}

	proj.CountermeasureEffectMappings = slices.Delete(proj.CountermeasureEffectMappings, idx, idx+1)
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// ClearCountermeasureEffectMappings removes all effect mappings.
func (s *Service) ClearCountermeasureEffectMappings(ctx context.Context, projID string) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	proj.CountermeasureEffectMappings = []schema.CountermeasureEffectMapping{}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// UpdateCountermeasureIntrusionMapping updates post-probabilities of an intrusion mode mapping.
func (s *Service) UpdateCountermeasureIntrusionMapping(ctx context.Context, projID string, mapID string, postProbs map[string]map[string]float64) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	found := false
	for i, mp := range proj.CountermeasureIntrusionMappings {
		if mp.ID == mapID {
			proj.CountermeasureIntrusionMappings[i].PostProbabilities = postProbs
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errMappingNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

// UpdateCountermeasureEffectMapping updates post-severities of an effect mapping.
func (s *Service) UpdateCountermeasureEffectMapping(ctx context.Context, projID string, mapID string, postSeverities map[string]map[string]float64) (*schema.Project, error) {
	proj, err := s.repo.GetProject(ctx, projID)
	if err != nil {
		return nil, err
	}
	found := false
	for i, mp := range proj.CountermeasureEffectMappings {
		if mp.ID == mapID {
			proj.CountermeasureEffectMappings[i].PostSeverities = postSeverities
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New(errMappingNotFound)
	}
	if errSave := s.repo.SaveProject(ctx, proj); errSave != nil {
		return nil, errSave
	}
	return proj, nil
}

func hasDuplicateName[T any](items []T, name string, excludeID string, getName func(T) string, getID func(T) string) bool {
	target := strings.TrimSpace(name)
	for _, item := range items {
		if excludeID != "" && getID != nil && getID(item) == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(getName(item)), target) {
			return true
		}
	}
	return false
}

func hasMappingPair[T any](items []T, id1, id2 string, getPair func(T) (string, string)) bool {
	for _, item := range items {
		a, b := getPair(item)
		if a == id1 && b == id2 {
			return true
		}
	}
	return false
}

func validateName(name string, emptyErrMsg string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New(emptyErrMsg)
	}
	if !utf8.ValidString(trimmed) {
		return "", errors.New(errNameInvalidUTF8)
	}
	if utf8.RuneCountInString(trimmed) > defaultMaxNameLength {
		return "", errors.New(errNameTooLong)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", errors.New(errNameControlChars)
		}
	}
	return trimmed, nil
}

func generateEntityID(format string) (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf(format, time.Now().UnixNano(), b), nil
}
