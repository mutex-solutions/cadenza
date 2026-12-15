package permission

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

const owner = "o_1"

var (
	t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	// s1 made the artifacts; s2 is another session on its machine (vm0);
	// s3 runs on another machine (macbook).
	s1 = permissiondomain.Viewer{Owner: owner, MachineID: "m_vm0", SessionID: "s_1"}
	s2 = permissiondomain.Viewer{Owner: owner, MachineID: "m_vm0", SessionID: "s_2"}
	s3 = permissiondomain.Viewer{Owner: owner, MachineID: "m_mac", SessionID: "s_3"}

	post   = permissiondomain.Artifact{ID: "t_post", Owner: owner, Author: permissiondomain.AuthorAgent, MachineID: "m_vm0", SessionID: "s_1"}
	canvas = permissiondomain.Artifact{ID: "t_canvas", Owner: owner, Author: permissiondomain.AuthorOwner}
)
