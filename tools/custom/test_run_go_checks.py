import importlib.util
import tempfile
import unittest
from pathlib import Path

_SCRIPT = Path(__file__).with_name("run_go_checks.py")
_SPEC = importlib.util.spec_from_file_location("run_go_checks", _SCRIPT)
assert _SPEC and _SPEC.loader
run_go_checks = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(run_go_checks)


class RunGoChecksTest(unittest.TestCase):
    def test_should_run_full(self):
        self.assertTrue(run_go_checks.should_run_full(["backend/internal/service/a.go"], True))
        self.assertTrue(run_go_checks.should_run_full(["backend/go.mod"], False))
        self.assertTrue(run_go_checks.should_run_full(["backend/go.sum"], False))
        self.assertTrue(run_go_checks.should_run_full(["backend/Makefile"], False))
        self.assertTrue(run_go_checks.should_run_full(["backend/ent/schema/user.go"], False))
        many = [f"backend/internal/service/f{i}.go" for i in range(26)]
        self.assertTrue(run_go_checks.should_run_full(many, False))
        self.assertFalse(run_go_checks.should_run_full(["backend/internal/service/a.go"], False))

    def test_build_tags_and_extract_test_funcs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            unit_f = root / "foo_test.go"
            unit_f.write_text(
                "//go:build unit\n\npackage svc\nfunc TestAlpha(t *testing.T) {}\nfunc TestBeta(t *testing.T) {}\nfunc TestAlpha(t *testing.T) {}\n",
                encoding="utf-8",
            )
            int_f = root / "foo_integration_test.go"
            int_f.write_text(
                "//go:build integration\n\npackage svc\nfunc TestIntOne(t *testing.T) {}\n",
                encoding="utf-8",
            )
            neg_f = root / "neg_test.go"
            neg_f.write_text(
                "//go:build !integration\n\npackage svc\nfunc TestNeg(t *testing.T) {}\n",
                encoding="utf-8",
            )
            self.assertTrue(run_go_checks.is_build_tag(unit_f, "unit"))
            self.assertFalse(run_go_checks.is_build_tag(unit_f, "integration"))
            self.assertTrue(run_go_checks.is_build_tag(int_f, "integration"))
            self.assertFalse(run_go_checks.is_build_tag(neg_f, "integration"))
            self.assertTrue(run_go_checks.is_unit_test_file(neg_f))
            self.assertEqual(run_go_checks.extract_test_funcs([unit_f, int_f]), ["TestAlpha", "TestBeta", "TestIntOne"])

    def test_changed_go_packages_and_commands(self):
        with tempfile.TemporaryDirectory() as tmp:
            backend = Path(tmp) / "backend"
            svc_dir = backend / "internal" / "service"
            repo_dir = backend / "internal" / "repository"
            mig_dir = backend / "migrations"
            svc_dir.mkdir(parents=True)
            repo_dir.mkdir(parents=True)
            mig_dir.mkdir(parents=True)

            (svc_dir / "alpha.go").write_text("package service\n", encoding="utf-8")
            (svc_dir / "alpha_test.go").write_text(
                "//go:build unit\n\npackage service\nfunc TestAlphaUnit(t *testing.T) {}\n",
                encoding="utf-8",
            )
            (svc_dir / "alpha_integration_test.go").write_text(
                "//go:build integration\n\npackage service\nfunc TestAlphaInt(t *testing.T) {}\n",
                encoding="utf-8",
            )
            (repo_dir / "store.go").write_text("package repository\n", encoding="utf-8")
            (repo_dir / "store_integration_test.go").write_text(
                "//go:build integration\n\npackage repository\nfunc TestStoreInt(t *testing.T) {}\n",
                encoding="utf-8",
            )
            (mig_dir / "mig_test.go").write_text("package migrations\n", encoding="utf-8")

            changed = [
                "backend/internal/service/alpha.go",
                "backend/internal/repository/store.go",
                "backend/migrations/255_test.sql",
                "backend/deleted_dir/gone.go",
            ]
            pkgs = run_go_checks.changed_go_packages(changed, backend)
            self.assertEqual(pkgs, ["./internal/repository", "./internal/service", "./migrations"])

            unit_cmds = run_go_checks.build_commands("unit", changed, backend, False)
            self.assertEqual(
                unit_cmds,
                [
                    ["go", "vet", "./..."],
                    ["go", "build", "-o", "/dev/null", "./cmd/server"],
                    ["go", "test", "-tags=unit", "./internal/repository"],
                    ["go", "test", "-tags=unit", "-run", "^$", "./internal/service"],
                    ["go", "test", "-tags=unit", "-count=1", "-run", "^(TestAlphaUnit)$", "./internal/service"],
                    ["go", "test", "-tags=unit", "./migrations"],
                ],
            )

            int_cmds = run_go_checks.build_commands("integration", changed, backend, False)
            self.assertEqual(
                int_cmds,
                [
                    ["go", "test", "-tags=integration", "./internal/repository"],
                    ["go", "test", "-tags=integration", "-run", "^$", "./internal/service"],
                    ["go", "test", "-tags=integration", "-count=1", "-run", "^(TestAlphaInt)$", "./internal/service"],
                ],
            )

    def test_mega_package_without_sibling_unit_test_falls_back_to_pkg(self):
        with tempfile.TemporaryDirectory() as tmp:
            backend = Path(tmp) / "backend"
            svc_dir = backend / "internal" / "service"
            svc_dir.mkdir(parents=True)
            (svc_dir / "helper.go").write_text("package service\n", encoding="utf-8")
            cmds = run_go_checks.build_commands("unit", ["backend/internal/service/helper.go"], backend, False)
            self.assertEqual(
                cmds,
                [
                    ["go", "vet", "./..."],
                    ["go", "build", "-o", "/dev/null", "./cmd/server"],
                    ["go", "test", "-tags=unit", "-run", "^$", "./internal/service"],
                    ["go", "test", "-tags=unit", "./internal/service"],
                ],
            )


if __name__ == "__main__":
    unittest.main()
