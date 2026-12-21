// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
)

// Only this allowlist may be written to a visitor file. Do not serialize a
// profile, network, access grant, local application address or private key.
type accessFile struct {
	Schema                  int
	Product, Protocol, Name string
	Endpoints               []string
	Certificate             string `json:",omitempty"`
}

func (f accessFile) validate() error {
	if f.Product != "RCFRP" || !validName(f.Name) ||
		!(f.Schema == 1 && (f.Protocol == "tcp" || f.Protocol == "udp") || f.Schema == 2 && f.Protocol == "balanced") {
		return errors.New("请使用 RCFRP 导出的访问文件")
	}
	p := profile{ID: "preview", Name: f.Name, Mode: "access-" + f.Protocol, Port: 20000, Edges: f.Endpoints, Certificate: f.Certificate}
	return validate([]profile{p})
}

func parseAccessFile(data []byte) (accessFile, error) {
	var f accessFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&f) != nil || dec.Decode(new(any)) != io.EOF {
		return accessFile{}, errors.New("访问文件格式无效")
	}
	return f, f.validate()
}

func (r *router) share(id string, version int) (accessFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.book.Current.Version != version {
		return accessFile{}, errors.New("配置已变化，请刷新后重试")
	}
	for _, p := range r.book.Current.Items {
		if !visibleIn(p, r.scopeLocked()) || p.ID != id || !p.Enabled || p.Archived || (p.Mode != "tcp" && p.Mode != "udp" && p.Mode != "balanced") {
			continue
		}
		f := accessFile{Schema: 1, Product: "RCFRP", Protocol: p.Mode, Name: p.Name, Endpoints: slices.Clone(p.Edges)}
		if p.Mode == "balanced" {
			k := r.routeKeys[id]
			if k == nil {
				return accessFile{}, errors.New("发布端证书不可用，请先恢复本机身份")
			}
			f.Schema = 2
			f.Certificate = k.public
		}
		return f, f.validate()
	}
	return accessFile{}, errors.New("请先启用要分享的 TCP、UDP 或多人均衡隧道")
}

func (r *router) shareAPI(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "请从本机客户端操作", 403)
		return
	}
	var in struct {
		ID      string
		Version int
	}
	if json.NewDecoder(http.MaxBytesReader(w, q.Body, 1024)).Decode(&in) != nil {
		http.Error(w, "缺少隧道信息", 400)
		return
	}
	f, e := r.share(in.ID, in.Version)
	if e != nil {
		http.Error(w, e.Error(), 409)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(f)
}
