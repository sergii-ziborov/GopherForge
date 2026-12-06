// Exports public lesson material without hidden tests, verified answers or progress.
import Foundation
struct GoSourceSnapshot { let files: [String:String]; let packagePattern: String; let entryFile: String; let workspaceReuseKey: String }
enum GoLanguage { static func module(_ name:String)->String { "module \(name)\n\ngo 1.27\n" } }
@main struct Export {
 static func main() throws {
  let resources = URL(fileURLWithPath: CommandLine.arguments[1]).deletingLastPathComponent()
  let guideData = try Data(contentsOf: resources.appendingPathComponent("LessonGuides.json"))
  let rawGuides = try JSONSerialization.jsonObject(with: guideData) as? [[String:Any]] ?? []
  let guides = Dictionary(uniqueKeysWithValues: rawGuides.compactMap { guide -> (String,[String:Any])? in
   guard let id = guide["id"] as? String else { return nil }; return (id,guide)
  })
  var units:[[String:Any]]=[]
  for unit in GoCourseCatalog.units {
   var lessons:[[String:Any]]=[]
   for l in unit.lessons {
    var d:[String:Any]=["id":l.id,"title":l.title,"objective":l.objective,"explanation":l.explanation,"tags":l.conceptTags]
    if let guide = guides[l.id] { d["guide"] = guide }
    switch l.task {
     case .reading:
      d["kind"]="reading"
      if let reading = ReadingLessonCatalog.reading(for: l.id) {
       d["reading"] = [
        "sections": reading.sections.map { section -> [String:Any] in
         var item:[String:Any] = ["title":section.title,"body":section.body]
         if let code=section.code { item["code"]=code }
         if let language=section.language { item["language"]=language }
         if let walkthrough=section.walkthrough { item["walkthrough"]=walkthrough }
         return item
        },
        "takeaway": reading.takeaway,
        "references": reading.references.map(\.absoluteString),
        "review": ["prompt": reading.reviewPrompt, "answer": reading.reviewAnswer],
        "quiz": ["question": reading.question, "correct": reading.reviewAnswer,
                 "alternatives": reading.wrongAnswers, "explanation": reading.nuance,
                 "hint": reading.hint]
       ]
       if let guide = reading.designGuide,
          let data = try? JSONEncoder().encode(guide),
          let object = try? JSONSerialization.jsonObject(with: data) {
        var content = d["reading"] as? [String:Any] ?? [:]
        content["designGuide"] = object
        d["reading"] = content
       }
      }
     case let .compile(starter, _):
      d["kind"] = "compile"
      d["source"] = starter
      if let test = l.publicTest { d["practiceTest"] = test }
      if let exercise = l.testExercise {
       d["sourceFile"] = l.editorFile
       d["referenceSource"] = exercise.implementation
      }
     case let .predict(source,question,answer): d["kind"]="predict";d["source"]=source;d["question"]=question;_ = answer
     case let .guidedTyping(target):d["kind"]="read";d["source"]=target
     case let .fillGaps(template,blanks):d["kind"]="gaps";d["source"]=template;d["blanks"]=blanks
    }
    lessons.append(d)
   }
   units.append(["id":unit.id,"title":unit.title,"summary":unit.summary,"translationNote":unit.translationNote,"lessons":lessons])
  }
  let data=try JSONSerialization.data(withJSONObject:units,options:[.prettyPrinted,.sortedKeys,.withoutEscapingSlashes])
  print(String(data:data,encoding:.utf8)!)
 }
}
