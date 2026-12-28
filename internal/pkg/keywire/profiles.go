package keywire

// EnvAdapter stands in Profile.SetEnv for the address of the adapter the CLI
// opened for the program.
const EnvAdapter = "$adapter"

// Profiles are the services a key can be used with. They stand here, not in
// the helper, because the CLI sets the program's environment.
func Profiles() []Profile {
	return []Profile{{
		Name:    "npm",
		Label:   "npm token",
		Address: "https://registry.npmjs.org:443",
		Methods: []string{"GET", "HEAD"},
		PassEnv: []string{"NPM_TOKEN", "npm_config_//registry.npmjs.org/:_authToken"},
		SetEnv: map[string]string{
			// An installed package's scripts would see the pass.
			"npm_config_ignore_scripts": "true",
			// As many as the helper lets through at once.
			"npm_config_maxsockets":  "4",
			"npm_config_https_proxy": EnvAdapter,
			// npm ignores an empty one, and a project's .npmrc could then name
			// hosts that go around the adapter.
			"npm_config_noproxy": "none.invalid",
		},
	}}
}

// Fields are what the person is asked for.
func (p Profile) Fields() []Field { return []Field{{Name: "token", Label: p.Label}} }
