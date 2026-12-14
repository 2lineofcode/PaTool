package app

import (
	"fmt"
	"math"
	"path"
	"strings"
)

type workflowDefinition struct {
	Name  string         `json:"name"`
	Nodes []workflowNode `json:"nodes"`
	Edges []workflowEdge `json:"edges"`
}

type workflowNode struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Position struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	} `json:"position"`
	Settings workflowSettings `json:"settings"`
}

type workflowSettings struct {
	Path              string              `json:"path,omitempty"`
	Model             string              `json:"model,omitempty"`
	Sensitivity       string              `json:"sensitivity,omitempty"`
	Max1080           bool                `json:"max1080,omitempty"`
	SkipCheck         *bool               `json:"skipCheck,omitempty"`
	SampleStart       *float64            `json:"sampleStart,omitempty"`
	OutputPolicy      string              `json:"outputPolicy,omitempty"`
	Compression       *compressionOptions `json:"compression,omitempty"`
	Language          string              `json:"language,omitempty"`
	Mode              string              `json:"mode,omitempty"`
	OverwriteCompress *bool               `json:"overwriteCompress,omitempty"`
	Folder            string              `json:"folder,omitempty"`
	Name              string              `json:"name,omitempty"`
}

type workflowEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Port   string `json:"port"`
}

func (d workflowDefinition) node(id string) workflowNode {
	for _, node := range d.Nodes {
		if node.ID == id {
			return node
		}
	}
	return workflowNode{}
}

func (d workflowDefinition) videoSource(id string) string {
	return d.source(id, "video")
}

func (d workflowDefinition) sampleSource(id string) string {
	for id != "" {
		node := d.node(id)
		if (node.Kind == "kiyo" || node.Kind == "compress") && node.Settings.SampleStart != nil {
			return id
		}
		id = d.videoSource(id)
	}
	return ""
}

func (d workflowDefinition) videoProducer(id string) workflowNode {
	node := d.node(id)
	for node.Kind == "subtitle" {
		node = d.node(d.videoSource(node.ID))
	}
	return node
}

func (d workflowDefinition) source(id, port string) string {
	for _, edge := range d.Edges {
		if edge.Target == id && edge.Port == port {
			return edge.Source
		}
	}
	return ""
}

func (d workflowDefinition) order(run bool) ([]workflowNode, error) {
	if len(d.Nodes) > 24 || len(d.Edges) > 48 {
		return nil, fmt.Errorf("Pipeline maksimal 24 node dan 48 sambungan.")
	}
	nodes := make(map[string]workflowNode, len(d.Nodes))
	inputs, sinks := 0, 0
	for _, node := range d.Nodes {
		if node.ID == "" || len(node.ID) > 64 || nodes[node.ID].ID != "" {
			return nil, fmt.Errorf("Identitas node tidak valid atau duplikat.")
		}
		switch node.Kind {
		case "input":
			inputs++
		case "sink":
			sinks++
		case "kiyo", "compress", "subtitle", "mux":
		default:
			return nil, fmt.Errorf("Jenis node tidak dikenali.")
		}
		if run {
			if err := node.Settings.validate(node.Kind); err != nil {
				return nil, err
			}
		}
		nodes[node.ID] = node
	}
	incoming := make(map[string]map[string]bool)
	outgoing := make(map[string][]string)
	degree := make(map[string]int)
	for _, edge := range d.Edges {
		source, target := nodes[edge.Source], nodes[edge.Target]
		if source.ID == "" || target.ID == "" || source.Kind == "sink" || target.Kind == "input" || edge.Source == edge.Target {
			return nil, fmt.Errorf("Sambungan node tidak valid.")
		}
		if edge.Port != "video" && (edge.Port != "subtitle" || source.Kind != "subtitle" || (target.Kind != "sink" && target.Kind != "mux")) {
			return nil, fmt.Errorf("Sambungkan port SRT dari Subtitle ke Tanam Subtitle atau Sink Output.")
		}
		if incoming[edge.Target] == nil {
			incoming[edge.Target] = make(map[string]bool)
		}
		if incoming[edge.Target][edge.Port] {
			return nil, fmt.Errorf("Satu port masukan hanya menerima satu sambungan.")
		}
		incoming[edge.Target][edge.Port] = true
		outgoing[edge.Source] = append(outgoing[edge.Source], edge.Target)
		degree[edge.Target]++
	}
	if run {
		if inputs != 1 || sinks > 1 {
			return nil, fmt.Errorf("Pipeline membutuhkan satu Input Source.")
		}
		for _, node := range d.Nodes {
			switch node.Kind {
			case "input":
				if len(outgoing[node.ID]) == 0 {
					return nil, fmt.Errorf("Sambungkan Input Source ke pipeline.")
				}
			case "sink":
				if degree[node.ID] == 0 {
					return nil, fmt.Errorf("Sambungkan video atau SRT ke Sink Output.")
				}
			default:
				if !incoming[node.ID]["video"] {
					return nil, fmt.Errorf("Sambungkan masukan video pada setiap node proses.")
				}
				if node.Kind == "mux" && !incoming[node.ID]["subtitle"] {
					return nil, fmt.Errorf("Sambungkan masukan SRT pada node Tanam Subtitle.")
				}
			}
		}
	}
	order := make([]workflowNode, 0, len(nodes))
	for _, node := range d.Nodes {
		if degree[node.ID] == 0 {
			order = append(order, node)
		}
	}
	for i := 0; i < len(order); i++ {
		for _, target := range outgoing[order[i].ID] {
			degree[target]--
			if degree[target] == 0 {
				order = append(order, nodes[target])
			}
		}
	}
	if len(order) != len(nodes) {
		return nil, fmt.Errorf("Pipeline tidak boleh memiliki sambungan berputar.")
	}
	return order, nil
}

func (s workflowSettings) validate(kind string) error {
	if kind == "kiyo" || kind == "compress" {
		if s.SampleStart != nil && (*s.SampleStart < 0 || math.IsNaN(*s.SampleStart) || math.IsInf(*s.SampleStart, 0)) {
			return fmt.Errorf("Detik mulai sample tidak valid.")
		}
		switch s.OutputPolicy {
		case "", "new", "overwrite", "ask":
		default:
			return fmt.Errorf("Pilihan file hasil tidak valid.")
		}
	}
	switch kind {
	case "input":
		if !mutablePath(s.Path) || !videoExtensions[strings.ToLower(path.Ext(s.Path))] {
			return fmt.Errorf("Pilih video di Input Source.")
		}
	case "kiyo":
		if (s.Model != "kiyo-ltx-v1" && s.Model != "kiyo-v4") ||
			(s.Sensitivity != "low" && s.Sensitivity != "normal" && s.Sensitivity != "high") {
			return fmt.Errorf("Model atau sensitivitas Kiyo tidak valid.")
		}
	case "compress":
		if s.Compression == nil {
			return fmt.Errorf("Pilih preset Compress.")
		}
		if _, err := normalizeCompression(*s.Compression); err != nil {
			return err
		}
	case "subtitle":
		if !validSubtitleOptions(s.Language, s.Mode) {
			return fmt.Errorf("Pilihan bahasa dan output Subtitle tidak valid.")
		}

	}
	return nil
}
