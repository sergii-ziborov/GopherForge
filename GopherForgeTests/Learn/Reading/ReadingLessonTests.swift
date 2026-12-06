import XCTest
@testable import GopherForge

final class ReadingLessonTests: XCTestCase {
    func testNewCurriculumIsReachableAndHasIndependentReviewEvidence() throws {
        let ids = GoConcept.curriculumExpansionTags
        XCTAssertEqual(ids.count, 15)
        XCTAssertEqual(GoCourseCatalog.unit(id: "sql")?.teachingLessons.count, 5)
        XCTAssertEqual(GoCourseCatalog.unit(id: "ai")?.teachingLessons.count, 4)
        for id in ids {
            let reading = try XCTUnwrap(ReadingLessonCatalog.reading(for: id))
            XCTAssertEqual(reading.conceptTag, id)
            XCTAssertEqual(GoCourseCatalog.lessons.filter { $0.id == id }.count, 1)
            XCTAssertTrue(GoConcept.all.contains(id))
            XCTAssertNotNil(LessonSymbol.byConcept[id])
            XCTAssertEqual(reading.designGuide?.flow.count, 4)
            XCTAssertNotNil(ReviewMatchCatalog.allPairs.first { $0.requiredLessonID == id })
            XCTAssertNotNil(MistakeReviewCatalog.all.first { $0.id == "reading.question.\(id)" })
        }
    }

    func testBufferOwnershipLessonsHaveDistinctReviewAndMistakeEvidence() throws {
        for id in ["stdlib.borrowed-buffers", "runtime.pool-ownership"] {
            let reading = try XCTUnwrap(ReadingLessonCatalog.reading(for: id))
            XCTAssertEqual(reading.conceptTag, id)
            XCTAssertTrue(GoConcept.all.contains(id))
            XCTAssertNotNil(LessonSymbol.byConcept[id])
            XCTAssertEqual(GoCourseCatalog.lessons.filter { $0.id == id }.count, 1)
            XCTAssertEqual(GoCourseCatalog.unit(containing: id)?.id, reading.unitID)
            let pair = try XCTUnwrap(ReviewMatchCatalog.allPairs.first { $0.requiredLessonID == id })
            XCTAssertEqual(pair.answer, reading.reviewAnswer)
            XCTAssertLessThanOrEqual(pair.prompt.count, MatchingDrill.maximumPromptCharacters)
            XCTAssertLessThanOrEqual(pair.answer.count, MatchingDrill.maximumAnswerCharacters)
            let check = try XCTUnwrap(MistakeReviewCatalog.all.first { $0.id == "reading.question.\(id)" })
            XCTAssertEqual(Set(check.question.options).count, 3)
            XCTAssertEqual(reading.designGuide?.flow.count, 4)
        }
    }

    func testEnvironmentExpansionIsReachableAndHasIndependentReviewEvidence() throws {
        let expanded = ReadingLessonCatalog.all.filter { GoConcept.environmentLessonTags.contains($0.id) }
        XCTAssertEqual(expanded.count, 24)
        XCTAssertEqual(Set(expanded.map(\.conceptTag)).count, 24)
        XCTAssertEqual(GoCourseCatalog.unit(id: "modules")?.teachingLessons.count, 14)
        XCTAssertEqual(GoCourseCatalog.unit(id: "datastores")?.teachingLessons.count, 12)
        XCTAssertEqual(GoCourseCatalog.lesson(after: "modules.tests")?.id, "modules.identity-versions")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "modules.startup-ownership")?.id, "concurrency.cancel-and-join")
        for reading in expanded {
            XCTAssertEqual(GoCourseCatalog.lessons.filter { $0.id == reading.id }.count, 1)
            XCTAssertNotNil(reading.designGuide)
            XCTAssertTrue(GoConcept.all.contains(reading.conceptTag))
            XCTAssertNotNil(LessonSymbol.byConcept[reading.conceptTag])
            XCTAssertLessThanOrEqual(reading.reviewPrompt.count, MatchingDrill.maximumPromptCharacters)
            XCTAssertLessThanOrEqual(reading.reviewAnswer.count, MatchingDrill.maximumAnswerCharacters)
            let match = try XCTUnwrap(ReviewMatchCatalog.allPairs.first { $0.requiredLessonID == reading.id })
            XCTAssertEqual(match.answer, reading.reviewAnswer)
            let question = try XCTUnwrap(MistakeReviewCatalog.all.first { $0.id == "reading.question.\(reading.id)" })
            XCTAssertEqual(question.question.options.count, 3)
            XCTAssertEqual(Set(question.question.options).count, 3)
        }
    }

    func testDevOpsPathHasExecutableModelsAndIndependentPractice() throws {
        let unit = try XCTUnwrap(GoCourseCatalog.unit(id: "devops"))
        XCTAssertEqual(unit.teachingLessons.count, 9)
        for id in GoConcept.devopsLessonTags {
            let reading = try XCTUnwrap(ReadingLessonCatalog.reading(for: id))
            XCTAssertEqual(GoCourseCatalog.lessons.filter { $0.id == id }.count, 1)
            XCTAssertTrue(GoConcept.all.contains(id)); XCTAssertNotNil(LessonSymbol.byConcept[id])
            XCTAssertNotNil(ReviewMatchCatalog.allPairs.first { $0.requiredLessonID == id })
            XCTAssertNotNil(MistakeReviewCatalog.all.first { $0.id == "reading.question.\(id)" })
            XCTAssertEqual(reading.designGuide?.flow.count, 4)
            XCTAssertEqual(Set(reading.wrongAnswers + [reading.reviewAnswer]).count, 3)
        }
    }

    func testDedicatedCoursesOwnTheirUnitsAndEveryReadingHasIndependentReview() throws {
        let tags = GoConcept.specializedCourseTags
        XCTAssertEqual(tags.count, 148)
        let expected = ["gin-foundations": 11, "gin": 14, "gin-project": 9, "gin-data": 9, "gin-edge": 10,
                        "blockchain-foundations": 8, "blockchain": 12,
                        "security": 4, "security-web": 8, "security-operations": 7,
                        "gamedev-loop": 8, "gamedev-systems": 8,
                        "sqlite-foundations": 7, "sqlite-data": 7, "sqlite-project": 5,
                        "drones-foundations": 6, "drones-control": 7, "drones-missions": 6,
                        "drones-autonomy": 10, "drones-operations": 9]
        for (unitID, count) in expected {
            XCTAssertEqual(GoCourseCatalog.unit(id: unitID)?.teachingLessons.count, count, unitID)
        }
        for course in CourseMembership.specialized {
            let package = try XCTUnwrap(CourseLibrary.shared.packages.first { $0.id == course.id }, course.id)
            XCTAssertEqual(package.units.map(\.id), course.units)
            XCTAssertNil(CourseLibrary.shared.packages.first { $0.id == "go" }?.units.first { course.units.contains($0.id) })
        }
        XCTAssertEqual(GoCourseCatalog.lesson(after: "gin.not-found-and-methods")?.id, "gin.routing-middleware")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "gin.server-lifecycle")?.id, "gin.auth-middleware")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "gin.config-startup")?.id, "gin.context-fallback")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "gin.webhook-receiver")?.id, "gin.upstream-clients")
        XCTAssertNil(GoCourseCatalog.lesson(after: "gin.rolling-deploys"), "A dedicated course ends inside itself")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "sqlite.foreign-keys")?.id, "sqlite.transactions-returning")
        XCTAssertNil(GoCourseCatalog.lesson(after: "sqlite.notes-repository"), "A dedicated course ends inside itself")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "drones.telemetry-noise")?.id, "drones.pid-altitude")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "drones.simulation-testing")?.id, "drones.rangefinders")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "drones.gps-denied")?.id, "drones.radio-link")
        XCTAssertEqual(GoCourseCatalog.lesson(after: "drones.incident-analysis")?.id, "drones.lab-sensor-trace")
        XCTAssertNil(GoCourseCatalog.lesson(after: "drones.lab-replay-comparison"), "A dedicated course ends inside itself")
        for id in tags {
            let reading = try XCTUnwrap(ReadingLessonCatalog.reading(for: id), id)
            XCTAssertEqual(reading.conceptTag, id)
            XCTAssertEqual(GoCourseCatalog.lessons.filter { $0.id == id }.count, 1, id)
            XCTAssertTrue(GoConcept.all.contains(id))
            XCTAssertNotNil(LessonSymbol.byConcept[id], id)
            XCTAssertEqual(reading.designGuide?.flow.count, 4, id)
            XCTAssertLessThanOrEqual(reading.reviewPrompt.count, MatchingDrill.maximumPromptCharacters, id)
            XCTAssertLessThanOrEqual(reading.reviewAnswer.count, MatchingDrill.maximumAnswerCharacters, id)
            XCTAssertEqual(ReviewMatchCatalog.allPairs.first { $0.requiredLessonID == id }?.answer, reading.reviewAnswer, id)
            let check = try XCTUnwrap(MistakeReviewCatalog.all.first { $0.id == "reading.question.\(id)" }, id)
            XCTAssertEqual(Set(check.question.options).count, 3, id)
            XCTAssertNotEqual(reading.hint, reading.nuance, id)
            XCTAssertTrue(reading.sections.contains { ($0.code ?? "").hasPrefix("package main") }, id)
        }
    }

    /// The Kubernetes course practises in the DevOps terminal's simulated
    /// cluster: every reading ends with a lab transcript (checked against the
    /// emulator by packages/devops-shell) instead of a Go program.
    func testKubernetesCourseReadingsEndInTheLabTerminal() throws {
        let tags = GoConcept.kubernetesCourseTags
        XCTAssertEqual(tags.count, 30)
        let expected = ["k8s-foundations": 6, "k8s-workloads": 7, "k8s-networking": 6, "k8s-config": 5, "k8s-operations": 6]
        for (unitID, count) in expected {
            XCTAssertEqual(GoCourseCatalog.unit(id: unitID)?.teachingLessons.count, count, unitID)
        }
        XCTAssertEqual(GoCourseCatalog.lesson(after: "k8s.declarative-apply")?.id, "k8s.deployments-replicasets")
        XCTAssertNil(GoCourseCatalog.lesson(after: "k8s.production-checklist"), "A dedicated course ends inside itself")
        let package = try XCTUnwrap(CourseLibrary.shared.packages.first { $0.id == "kubernetes" })
        XCTAssertEqual(package.labs.count, 11)
        XCTAssertTrue(package.labs.allSatisfy { $0.setup != nil }, "every cluster lab prepares its own cluster")
        for id in tags {
            let reading = try XCTUnwrap(ReadingLessonCatalog.reading(for: id), id)
            XCTAssertEqual(reading.conceptTag, id)
            XCTAssertTrue(GoConcept.all.contains(id))
            XCTAssertNotNil(LessonSymbol.byConcept[id], id)
            XCTAssertLessThanOrEqual(reading.reviewPrompt.count, MatchingDrill.maximumPromptCharacters, id)
            XCTAssertLessThanOrEqual(reading.reviewAnswer.count, MatchingDrill.maximumAnswerCharacters, id)
            XCTAssertEqual(ReviewMatchCatalog.allPairs.first { $0.requiredLessonID == id }?.answer, reading.reviewAnswer, id)
            let check = try XCTUnwrap(MistakeReviewCatalog.all.first { $0.id == "reading.question.\(id)" }, id)
            XCTAssertEqual(Set(check.question.options).count, 3, id)
            XCTAssertNotEqual(reading.hint, reading.nuance, id)
            let lab = try XCTUnwrap(reading.sections.first { $0.title == "Try it in the lab terminal" }, id)
            XCTAssertEqual(lab.language, "bash", id)
            XCTAssertTrue(lab.code?.contains("kind create cluster") == true || lab.code?.contains("cluster create") == true, id)
        }
    }

    func testBundledReadingsAreIntegratedExactlyOnceAndPreserveOriginalCourse() {
        // 182 earlier readings, 129 in the dedicated Go courses (38 of them drones), 30 in Kubernetes.
        XCTAssertEqual(ReadingLessonCatalog.all.count, 360)
        XCTAssertEqual(GoCourseCatalog.units.count, 52)
        XCTAssertEqual(GoCourseCatalog.teachingLessons.count, 411)
        XCTAssertEqual(GoCourseCatalog.challenges.count, 22)
        XCTAssertEqual(GoCourseCatalog.lessons.count, 433)
        for reading in ReadingLessonCatalog.all {
            XCTAssertEqual(GoCourseCatalog.lessons.filter { $0.id == reading.id }.count, 1, reading.id)
            XCTAssertEqual(GoCourseCatalog.unit(containing: reading.id)?.id, reading.unitID)
            if let predecessor = reading.afterLessonID {
                let ids = GoCourseCatalog.unit(containing: reading.id)?.lessons.map(\.id) ?? []
                let before = ids.firstIndex(of: predecessor)
                let after = ids.firstIndex(of: reading.id)
                XCTAssertEqual(after, before.map { $0 + 1 }, reading.id)
            }
            if let successor = reading.beforeLessonID {
                let ids = GoCourseCatalog.unit(containing: reading.id)?.lessons.map(\.id) ?? []
                XCTAssertEqual(ids.firstIndex(of: reading.id).map { $0 + 1 },
                               ids.firstIndex(of: successor), reading.id)
            }
            XCTAssertFalse(reading.lesson.requiresCompiler)
            XCTAssertTrue(reading.lesson.canSelfReport)
            XCTAssertFalse(reading.lesson.isChallenge)
            XCTAssertNil(reading.lesson.checkSnapshot(source: ""))
        }
    }

    func testReadingsContainWorkedCodeWalkthroughsUseCasesAndOfficialReferences() {
        let hosts: Set<String> = ["go.dev", "pkg.go.dev", "gin-gonic.com", "github.com",
            "redis.io", "www.mongodb.com", "kubernetes.io", "www.gnu.org", "docs.docker.com", "docs.podman.io",
            "git-scm.com", "curl.se", "www.freedesktop.org", "blog.cleancoder.com",
            "alistair.cockburn.us", "jeffreypalermo.com", "www.jimmybogard.com",
            "www.domainlanguage.com", "martinfowler.com", "learn.microsoft.com",
            "grpc.io", "docs.aws.amazon.com", "www.informit.com", "gopherforge.app",
            "developers.openai.com", "learn.chatgpt.com", "code.claude.com", "cursor.com",
            "www.postgresql.org", "microservices.io", "opentelemetry.io", "geth.ethereum.org",
            "ethereum.org", "eips.ethereum.org", "www.rfc-editor.org", "owasp.org",
            "sre.google", "developer.hashicorp.com", "docs.github.com", "prometheus.io", "modelcontextprotocol.io", "protobuf.dev", "kafka.apache.org", "raft.github.io", "www.microsoft.com", "www.cs.columbia.edu",
            "cheatsheetseries.owasp.org", "developer.mozilla.org", "bitcoin.org", "developer.bitcoin.org",
            "docs.cosmos.network", "ebitengine.org", "gafferongames.com", "www.redblobgames.com",
            "gameprogrammingpatterns.com", "www.sqlite.org", "kubectl.docs.kubernetes.io", "kind.sigs.k8s.io",
            "helm.sh", "gateway-api.sigs.k8s.io", "network-policy-api.sigs.k8s.io", "coredns.io",
            "book.kubebuilder.io", "12factor.net",
            "mavlink.io", "docs.px4.io", "ardupilot.org", "en.wikipedia.org", "www.faa.gov", "www.easa.europa.eu"]
        for reading in ReadingLessonCatalog.all {
            XCTAssertGreaterThan(reading.introduction.count, 100, reading.id)
            XCTAssertGreaterThanOrEqual(reading.sections.count, 3, reading.id)
            XCTAssertTrue(reading.sections.contains { !($0.code ?? "").isEmpty }, reading.id)
            XCTAssertTrue(reading.sections.filter { $0.code != nil }.allSatisfy {
                ($0.walkthrough?.count ?? 0) > 80 && $0.language != nil
            }, reading.id)
            XCTAssertTrue(reading.sections.allSatisfy { $0.body.count > 100 }, reading.id)
            XCTAssertGreaterThan(reading.takeaway.count, 80, reading.id)
            XCTAssertFalse(reading.references.isEmpty, reading.id)
            XCTAssertTrue(reading.references.allSatisfy {
                $0.scheme == "https" && hosts.contains($0.host ?? "")
            }, reading.id)
        }
    }

    @MainActor
    func testReadingCompletionPersistsWithoutEverCallingTheCompiler() async throws {
        let directory = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: directory) }
        let url = directory.appending(path: "progress.json")
        let store = LearningProgressStore(storageURL: url)
        let lesson = try XCTUnwrap(GoCourseCatalog.lesson(id: "runtime.pool-ownership"))
        let model = LessonModel(lesson: lesson, store: store, testRunner: { _ in
            XCTFail("Reading a lesson must never invoke compilation")
            return .failure(phase: .test, detail: "Unexpected compiler call")
        })
        await model.prewarm()
        await model.check()
        XCTAssertFalse(model.canCheck)
        await model.markCompleted()
        XCTAssertTrue(model.isCompleted)
        XCTAssertFalse(model.isCompilerVerified)
        let restored = LearningProgressStore(storageURL: url)
        let completed = try await restored.completedLessonIDs()
        let verified = try await restored.compilerVerifiedLessonIDs()
        XCTAssertTrue(completed.contains(lesson.id))
        XCTAssertFalse(verified.contains(lesson.id))
    }
}
