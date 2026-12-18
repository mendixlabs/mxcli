// SPDX-License-Identifier: Apache-2.0

package executor

import "testing"

// ako/mxcli#3156 — two calls both storing their (Void) result in $R, as Studio
// Pro writes them. Replacing or dropping one was refused: the replacement
// "declares $R, which the nanoflow already has" (the other call), and the other
// call's own `$R =` counted as a read of the first one's $R.
const sharedOutputSetup = `mdl 1;
create javascript action MyFirstModule.JS_Ping3156 (Text: String) returns Void platform Web
as $$
return Promise.resolve();
$$;
create nanoflow MyFirstModule.NAN_Shared3156 ()
begin
  $R = call javascript action MyFirstModule.JS_Ping3156 (Text = 'one');
  $R = call javascript action MyFirstModule.JS_Ping3156 (Text = 'two');
  log info node 'Orders' 'done';
end;`

func TestAlterFlow_SharedOutputName_3156(t *testing.T) {
	cases := []struct{ name, src string }{
		{"replace with the same output", `mdl 1;
alter nanoflow MyFirstModule.NAN_Shared3156 { replace $R @1 with begin
  $R = call javascript action MyFirstModule.JS_Ping3156 (Text = 'changed'); end; };`},
		{"replace without an output", `mdl 1;
alter nanoflow MyFirstModule.NAN_Shared3156 { replace $R @1 with begin
  call javascript action MyFirstModule.JS_Ping3156 (Text = 'changed'); end; };`},
		{"drop", `mdl 1;
alter nanoflow MyFirstModule.NAN_Shared3156 { drop $R @1; };`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			exec := openScopeFixture(t)
			if err := agreeExec(t, exec, sharedOutputSetup); err != nil {
				t.Fatalf("setup: %v", err)
			}
			scopeAgree(t, exec, c.src, "")
		})
	}
}

// CONTROL: a real reader of $R @1 still blocks dropping it.
func TestAlterFlow_SharedOutputName_RealReaderStillBlocks_3156(t *testing.T) {
	exec := openScopeFixture(t)
	if err := agreeExec(t, exec, `mdl 1;
create microflow MyFirstModule.MF_Reader3156 () returns String
begin
  $R = call microflow MyFirstModule.ScopeHelper();
  log info node 'T' $R;
  return $R;
end;`); err != nil {
		t.Fatalf("setup: %v", err)
	}
	scopeAgree(t, exec, `mdl 1;
alter microflow MyFirstModule.MF_Reader3156 { drop $R @1; };`, "is still used by")
}
