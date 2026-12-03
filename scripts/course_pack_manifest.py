"""Publish byte-identical, complete course documents and the app's pinned index."""
from pathlib import Path
import json,hashlib,shutil,sys
root=Path(__file__).resolve().parents[1]
out=root/'website/public/downloads/courses';out.mkdir(parents=True,exist_ok=True)
labels={
 'go':('Go: language and services','Go language, runtime, services, architecture, patterns, data stores and coding agents.'),
 'devops':('DevOps and reliability','Command line, containers, Kubernetes, delivery, SLOs and incident recovery.'),
 'interview':('Interview preparation','Worked interview guides and interactive algorithm walkthroughs.'),
 # Dedicated courses. Older catalogs published their first units inside the Go course.
 'gin':('Gin: web services in Go','From the first route to a deployed REST API: binding, middleware, auth, rate limits, data access, streaming, upstream clients, versioning and rolling deploys.'),
 'blockchain':('Blockchain infrastructure in Go','Hashes, Merkle proofs, signatures and RLP, then Ethereum RPC, exact units, fees, transactions, events and key custody.'),
 'security':('Secure Go services','Authorization, injection, XSS, CSRF, sessions, file and command safety, secrets, encryption, tokens and supply chain.'),
 'gamedev':('Game development in Go','Game loops, Ebitengine structure, input, physics, collisions, pathfinding, procedural worlds and multiplayer.'),
 'sqlite':('SQLite with Go','database/sql and drivers, pragmas and the pool, types and keys, transactions, WAL and locking, UPSERT, JSON, FTS5, query plans, migrations and a tested repository.'),
 'kubernetes':('Kubernetes in practice','Cluster architecture and kubectl, workloads and rollouts, probes and resources, Services, DNS, Ingress and policies, config, storage and RBAC, autoscaling, failures and debugging, with labs in a simulated cluster.'),
 'drones':('Drones with Go','Drone software architecture, MAVLink and telemetry, PID and cascaded control, Kalman filters, missions, geofences and failsafes, rangefinders and obstacle avoidance, maps, precision landing and flying without GPS, then links, logs, preflight checks, Remote ID and fleet operations, with flights you can replay.')}
manifest=[]
source_dir=Path(sys.argv[1]) if len(sys.argv)>1 else root/'build/Resources/CourseFixtures'
fixtures=root/'build/Resources/CourseFixtures'
fixtures.mkdir(parents=True,exist_ok=True)
for id in labels:
 candidates=list(source_dir.glob(id+'-*.gfcourse.json'))
 assert len(candidates)==1, 'Generate into a clean directory before creating the catalog'
 source=candidates[0]
 data=source.read_bytes();pack=json.loads(data);lessons=[x for u in pack['units'] for x in u['lessons']]
 kinds=[next(iter(x['task'])) for x in lessons]
 item=dict(id=id,title=labels[id][0],summary=labels[id][1],revision=pack['revision'],fileName=source.name,
  byteCount=len(data),sha256=hashlib.sha256(data).hexdigest(),lessonIDs=[x['id'] for x in lessons],
  unitCount=len(pack['units']),teachingCount=sum(x!='predict' for x in kinds),challengeCount=kinds.count('predict'),
  interviewCount=len(pack.get('interview',{}).get('questions',[])),labCount=len(pack['labs']),interviewIDs=[q['id'] for q in pack.get('interview',{}).get('questions',[])])
 manifest.append(item);shutil.copyfile(source,out/source.name)
 if source.resolve() != (fixtures/source.name).resolve():shutil.copyfile(source,fixtures/source.name)
 (out/(source.name+'.sha256')).write_text(item['sha256']+'  '+source.name+'\n')
encoded=json.dumps(manifest,indent=2,ensure_ascii=False)+'\n'
(root/'GopherForge/Resources/CourseDownloads.json').write_text(encoded)
(out/'catalog.json').write_text(encoded)
(root/'website/src/content/course-downloads.json').write_text(encoded)
print('\n'.join(f"{x['id']}: {x['byteCount']:,} bytes, {x['teachingCount']} teaching + {x['challengeCount']} challenges, {x['interviewCount']} interview guides" for x in manifest))
