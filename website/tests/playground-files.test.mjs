import test from "node:test";
import assert from "node:assert/strict";
import {
  duplicateName,
  goPackageName,
  modulePath,
  newFileName,
  newPackage,
  packageFor,
  starterSource,
  starters,
  validFolders,
  validateSource,
} from "../src/lib/playground-files.ts";

const project = {
  "go.mod": "module example.com/app\n\ngo 1.27.1\n",
  "main.go": "package main\n\nfunc main() {}\n",
  "store/store.go": "// Package store keeps things.\npackage store\n",
  "store/store_ext_test.go": "package store_test\n",
  "only_tests/x_test.go": "package widgets_test\n",
};

test("a typed name becomes a Go file unless it already names something else", () => {
  assert.equal(newFileName("util"), "util.go");
  assert.equal(newFileName("  ./handlers/user  "), "handlers/user.go");
  assert.equal(newFileName("notes.md"), "notes.md");
  assert.equal(newFileName("Makefile"), "Makefile");
  assert.equal(newFileName("go.sum"), "go.sum");
  assert.equal(newFileName("lib_test"), "lib_test.go");
  assert.throws(() => newFileName("   "), /Type a file name/);
});

test("package names come from the folder's existing files, then from the folder", () => {
  assert.equal(packageFor(project, "helpers.go"), "main");
  assert.equal(packageFor(project, "store/cache.go"), "store");
  // An external test package names its base package.
  assert.equal(packageFor(project, "only_tests/widget.go"), "widgets");
  assert.equal(packageFor(project, "new-thing/a.go"), "newthing");
  assert.equal(goPackageName("2d"), "pkg2d");
  assert.equal(goPackageName("type"), "typepkg");
  assert.equal(goPackageName("---"), "pkg");
});

test("new files start valid: a package clause, and tests get a test function", () => {
  assert.equal(starterSource(project, "store/cache.go"), "package store\n");
  assert.equal(starterSource(project, "notes.md"), "");
  const test1 = starterSource(project, "store/cache_test.go");
  assert.match(test1, /^package store\n/);
  assert.match(test1, /import "testing"/);
  assert.match(test1, /func TestCache\(t \*testing\.T\)/);
  // TestMain(*testing.T) would be rejected by go test.
  assert.match(
    starterSource(project, "main_test.go"),
    /func TestProgram\(t \*testing\.T\)/,
  );
  assert.match(
    starterSource(project, "string_utils_test.go"),
    /func TestStringUtils\(/,
  );
});

test("a new package is a folder whose file declares it, importable under the module path", () => {
  assert.equal(modulePath(project), "example.com/app");
  assert.equal(modulePath({ "main.go": "package main" }), "playground");
  const pkg = newPackage(project, "internal", "mathx");
  assert.deepEqual(
    [pkg.path, pkg.importPath, pkg.name],
    ["internal/mathx/mathx.go", "example.com/app/internal/mathx", "mathx"],
  );
  assert.match(pkg.text, /^\/\/ Package mathx .*\npackage mathx\n$/);
  validateSource({ ...project, [pkg.path]: pkg.text });
  for (const bad of ["Math", "math-x", "1x", "func", ""])
    assert.throws(() => newPackage(project, "", bad), /lowercase Go name/);
  assert.throws(() => newPackage(project, "", "store"), /already exists/);
});

test("copies get a free name and stay tests when the original was one", () => {
  assert.equal(duplicateName(project, "main.go"), "main_copy.go");
  assert.equal(
    duplicateName({ ...project, "main_copy.go": "" }, "main.go"),
    "main_copy2.go",
  );
  assert.equal(
    duplicateName(project, "store/store_ext_test.go"),
    "store/store_ext_copy_test.go",
  );
  assert.equal(duplicateName({ "go.mod": "" }, "go.mod"), "go_copy.mod");
  assert.equal(duplicateName({ Makefile: "" }, "Makefile"), "Makefile_copy");
});

test("saved empty folders are kept only when they are safe and do not clash with files", () => {
  assert.deepEqual(
    validFolders(
      ["docs", "docs", "../up", "main.go", "main.go/inner", "store/empty", 7],
      project,
    ),
    ["docs", "store/empty"],
  );
  assert.deepEqual(validFolders("docs", project), []);
});

test("the New project starters are valid projects", () => {
  for (const starter of Object.values(starters))
    validateSource({ ...starter.files });
  assert.match(starters.package.files["main.go"], /"playground\/greet"/);
});
