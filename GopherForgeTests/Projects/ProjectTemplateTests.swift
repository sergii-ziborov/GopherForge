import XCTest
@testable import GopherForge

final class ProjectTemplateTests: XCTestCase {
    /// A template either builds offline or says on its tile that it downloads.
    func testEveryRequirementIsVendoredOrAnnounced() {
        for template in ProjectTemplate.all {
            let project = template.project(named: "Forge")
            let module = try? XCTUnwrap(project.module, "\(template.id) has no go.mod")
            let requirements = module?.requirements ?? []
            switch template.dependencies {
            case .none:
                XCTAssertTrue(requirements.isEmpty, "\(template.id) declares dependencies")
                XCTAssertNil(template.dependencyNote)
            case .bundledGin, .bundledSQLite, .bundledDrone:
                let vendored = project.files["vendor/modules.txt"] ?? ""
                for requirement in requirements {
                    XCTAssertTrue(vendored.contains(requirement.path), "\(template.id): \(requirement.path) not vendored")
                }
                XCTAssertEqual(template.dependencyNote?.hasPrefix("Offline"), true)
            case .modules:
                XCTAssertFalse(requirements.isEmpty)
                let sum = project.files["go.sum"] ?? ""
                for requirement in requirements {
                    XCTAssertTrue(sum.contains("\(requirement.path) \(requirement.version) h1:"),
                                  "\(template.id): go.sum misses \(requirement.path)")
                }
                XCTAssertEqual(template.dependencyNote?.hasPrefix("Downloads"), true)
            }
        }
    }

    func testTemplateIdentifiersAreUniqueAndEverySectionIsUsed() {
        let ids = ProjectTemplate.all.map(\.id)
        XCTAssertEqual(Set(ids).count, ids.count)
        for section in ProjectTemplate.Section.allCases {
            XCTAssertTrue(ProjectTemplate.all.contains { $0.section == section },
                          "\(section) has no template")
        }
        XCTAssertNotNil(ProjectTemplate.all.first { $0.id == "gin-api" }, "Gin is the most asked-for starter")
    }

    func testEveryTemplateHasAMainPackageAndBuildsClean() {
        for template in ProjectTemplate.all {
            let project = template.project(named: "Forge")
            let report = ProjectCompatibilityReport.scan(project)
            if case .modules = template.dependencies {
                // Honest, not broken: the first build fetches the modules.
                XCTAssertEqual(report.status, .inspect, "\(template.id): \(report.notes)")
                XCTAssertTrue(report.notes.contains { $0.contains("downloads the modules") }, "\(template.id)")
            } else {
                XCTAssertEqual(report.status, .ready, "\(template.id): \(report.notes)")
            }
        }
    }

    func testModulePathIsNormalised() {
        XCTAssertEqual(ProjectTemplate.modulePath(for: "My First Forge!"), "my-first-forge")
        XCTAssertEqual(ProjectTemplate.modulePath(for: ""), "gopherforge-project")
    }

    func testCompatibilityReportDetectsCgo() {
        let project = GopherForgeProject(
            name: "cgo",
            files: [
                "go.mod": "module m\n\ngo 1.27\n",
                "main.go": "package main\n\nimport \"C\"\n\nfunc main() {}\n",
            ],
            entryFile: "main.go",
            provenance: nil
        )
        let report = ProjectCompatibilityReport.scan(project)
        XCTAssertTrue(report.notes.contains { $0.contains("cgo") })
    }

    func testPackageDirectoriesFollowTheFileLayout() {
        let project = GopherForgeProject(
            name: "layered",
            files: [
                "go.mod": "module m\n\ngo 1.27\n",
                "main.go": "package main\n\nfunc main() {}\n",
                "internal/build/build.go": "package build\n",
            ],
            entryFile: "main.go",
            provenance: nil
        )
        XCTAssertEqual(project.packageDirectories, [".", "internal/build"])
    }
}
