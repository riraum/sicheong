# 시청 (Sicheong) / City hall
> Go project to learn ([CRUD](https://en.wikipedia.org/wiki/Create,_read,_update_and_delete)).

# Background
Before, focused on the basics in Go and wrote a Hackernews CLI.
Had also done basic, static sites, with HTML, CSS and JavaScript.
Now, a simple CRUD project, in Go.

Wrote some basic CSS rules and for the rest used Pico CSS framework.
Instead a lot of time was used to learn about authentication and deployment.

Authentication should has quite some room for improvement, but deployment feels alright.

Researched usage of an ORM or SQL query builder such as GORM, ent, sqlc, sqlx, sqirrel and the likes.
Experiemented with GORM a bit, but reverted to pure SQL queries as it seemed to both make it easier and harder.

Also considered using PostgreSQL, instead of SQLite, as that's what "real projects" do. Instead decided to double down on SQLite and learn how to make it work.
Deployed the database on 3 persistent volumes on fly.io. Not yet done, but could be periodically saved to S3-like storage.
Some posts that helped make that decision:

https://fly.io/blog/all-in-on-sqlite-litestream/

https://fly.io/blog/litestream-revamped/

https://kentcdodds.com/blog/i-migrated-from-a-postgres-cluster-to-distributed-sqlite-with-litefs

Other sources that helped apart from the Go documentation, are linked in the respective PRs.

# External packages/assets used
- Mattn Go SQLite driver: github.com/mattn/go-sqlite3
- Pico CSS framework: https://picocss.com/


# Database setup

- The app uses a SQLite file at `litefs/sq.db`. The folder is created on start if it doesn't exist.
- On first start, the app creates the tables and seeds 3 authors (Alpha, Bravo, Charlie, password `abc`) and 3 posts.
- To reset the data, stop the app, delete `litefs/sq.db`, and start it again.
- Tables: `authors`, `posts`, `votes`. Indexes: `posts_author_idx`, `votes_post_idx`. See the [ER model](ER-MODEL.md).
- Use cases and their status: [Use cases](USE-CASES.md).

## Data

A fresh database holds 3 authors, 3 posts, and 0 votes. The fixed seed values are filled in `Fill` in `db/db.go`. The votes table starts empty, so the many-to-many relationship is shown by the schema, not by seed data.


# Security
- See [Threat Model](THREAT-MODEL.md)
- And [Security Measures](SECURITY-MEASURES.md)

# Development
Requires
  - Go >=1.25

Then
- Clone repo
- Run it with `go run main.go`, then open http://localhost:8081
- Run the tests: `go test ./...`

For deployment on fly.io
- use their CLI
- create 3 persistent volumes for a persistent sqlite database, mount them as `litefs` folder
- read their guides for LiteFS and deployment in general
- can use the repos `fly-deploy.yml`, `fly.toml`, `litefs.yml` and LiteFS specific `Dockerfile-litefs` to see what you have to adjust


# Deployed:
- On fly.io
https://sicheong.fly.dev/
- On render.com
https://si-cheong.onrender.com/
- On Google Cloud Computing (GCP)
Deployed in the past on GCP's Google Kubernetes Engine (GKE)

# sicheong on fly.io: LiteFS Architecture (NRT, FRA, DFW)

This diagram shows how the `riraum/sicheong` Go app is built from GitHub and deployed to fly.io. One LiteFS primary runs in Tokyo (`nrt`), and replicas run in Frankfurt (`fra`) and Dallas (`dfw`). Each region has its own machine and its own `litefs` volume. Writes go to the primary, and reads are served locally in each region.

```mermaid
flowchart LR
    Developer[Developer]
    GH[Github riraum/sicheong master]
    GHA[GitHub Actions fly-deploy.yml]
    User[User]

    subgraph FLY[fly.io app: sicheong]
        Builder[Remote builder Dockerfile-litefs]
        Registry[Fly image registry]
        Consul[Consul lease litefs/sicheong]

        subgraph NRT[nrt Tokyo - primary]
            M1[Machine LiteFS proxy 8080 and app 8081]
            V1[(Volume litefs at /var/lib/litefs)]
        end

        subgraph FRA[fra Frankfurt - replica]
            M2[Machine LiteFS proxy 8080 and app 8081]
            V2[(Volume litefs at /var/lib/litefs)]
        end

        subgraph DFW[dfw Dallas - replica]
            M3[Machine LiteFS proxy 8080 and app 8081]
            V3[(Volume litefs at /var/lib/litefs)]
        end
    end

    Developer -->|git push| GH
    GH -->|push to master| GHA
    GHA -->|flyctl deploy --remote-only| Builder
    Builder --> Registry
    Registry -->|pull image| M1
    Registry -->|pull image| M2
    Registry -->|pull image| M3

    User -->|HTTPS sicheong.fly.dev| M2
    User -->|HTTPS sicheong.fly.dev| M3
    User -->|HTTPS sicheong.fly.dev| M1

    M2 -->|writes forwarded| M1
    M3 -->|writes forwarded| M1
    M1 -->|WAL replication| M2
    M1 -->|WAL replication| M3

    M1 <-->|leader lease| Consul
    M2 <-->|lease check| Consul
    M3 <-->|lease check| Consul

    M1 --- V1
    M2 --- V2
    M3 --- V3
```

## Components

| Component | Location | Role |
| --- | --- | --- |
| Developer | External | Pushes code to the `master` branch |
| Github | External | Hosts `riraum/sicheong`, including `Dockerfile-litefs`, `litefs.yml`, `fly.toml` and the workflow |
| GitHub Actions (fly-deploy.yml) | External | Runs `flyctl deploy --remote-only` on each push to `master` |
| Remote builder | fly.io | Builds the image from `Dockerfile-litefs` (Go binary plus LiteFS 0.5) |
| Fly image registry | fly.io | Stores the built image that every regional machine pulls |
| Consul lease | fly.io | Holds the LiteFS primary lease (`litefs/sicheong` key) |
| Machine, nrt | Tokyo | Primary: accepts writes and replicates the SQLite file to the replicas |
| Machine, fra | Frankfurt | Replica: serves reads locally and forwards writes to the primary |
| Machine, dfw | Dallas | Replica: serves reads locally and forwards writes to the primary |
| Volume `litefs`, nrt | Tokyo | Persistent disk at `/var/lib/litefs` for the primary's LiteFS data |
| Volume `litefs`, fra | Frankfurt | Persistent disk at `/var/lib/litefs` for the Frankfurt replica |
| Volume `litefs`, dfw | Dallas | Persistent disk at `/var/lib/litefs` for the Dallas replica |
| User | External | Reaches the app at `sicheong.fly.dev` through the fly.io edge |

## Flows

**Build and deploy flow**
1. The developer pushes to `master` on Github.
2. The GitHub Actions workflow `fly-deploy.yml` runs `flyctl deploy --remote-only`.
3. The fly.io remote builder builds the image from `Dockerfile-litefs` and pushes it to the Fly registry.
4. Each regional machine (nrt, fra, dfw) pulls the same image and starts LiteFS, which serves the SQLite file at `litefs/sq.db`.

**Read flow**
1. A user request reaches the nearest region.
2. The LiteFS proxy on port 8080 forwards it to the app on port 8081.
3. Reads come from the local replica in that region.

**Write flow**
1. A write from FRA or DFW reaches the local LiteFS proxy.
2. The proxy forwards the write to the primary in NRT.
3. The primary commits the transaction and replicates it to the FRA and DFW replicas.

## Notes

- **Region codes:** `nrt` is Tokyo, `fra` is Frankfurt and `dfw` is Dallas.
- **Volumes:** Fly volumes are tied to one region and one machine, so each region has its own `litefs` volume.
- **Code storage:** the built code is an image in the Fly registry, not a volume. Volumes only hold the SQLite data.

# GCP GKE Cluster Architecture

This diagram shows how a developer's code and container images reach a Kubernetes workload on Google Kubernetes Engine (GKE), and how end users reach that workload through a load balancer.

```mermaid
flowchart LR
    Developer[Developer]
    Github[Github]
    Kubectl[Kubectl]
    User[User]

    subgraph GCP[GCP]
        AR[Artifact Registry]

        subgraph GKE[GKE Cluster]
            subgraph CP[Control Plane]
                API[API Server]
            end

            subgraph NODES[Nodes]
                Pod1[Pod]
                Pod2[Pod]
                Pod3[Pod]
            end

            SVC[Service]
            LB[Load Balancer]
        end
    end

    Developer --> Github
    Developer --> AR
    Developer --> Kubectl
    Github --> AR
    Kubectl --> API
    AR --> NODES
    API --> NODES
    NODES --> SVC
    SVC --> LB
    LB --> User

    classDef external fill:#2563eb,color:#ffffff,stroke:none
    classDef tool fill:#bdbdbd,color:#000000,stroke:none
    classDef gcp fill:#5ac8fa,color:#000000,stroke:none
    classDef api fill:#34c759,color:#000000,stroke:none
    class Developer,User,Kubectl external
    class Github tool
    class AR,CP,NODES,SVC,LB gcp
    class API api
```

## Components

| Component | Layer | Role |
| --- | --- | --- |
| Developer | External | Writes code, builds and pushes container images, and deploys with kubectl |
| Github | Source control | Hosts the application source code and feeds the build pipeline |
| Kubectl | Tooling | Command-line client that sends deployment and management requests to the cluster |
| Artifact Registry | GCP | Stores container images that the cluster pulls when starting Pods |
| Control Plane | GKE | Manages cluster state and scheduling |
| API Server | GKE (Control Plane) | Entry point for all cluster requests, including those from kubectl |
| Nodes | GKE | Worker machines that run the Pods and pull images from Artifact Registry |
| Pod | GKE (Nodes) | Running instances of the application containers |
| Service | GKE | Gives the Pods a stable address and distributes traffic among them |
| Load Balancer | GCP / GKE | Exposes the Service to the internet with a public IP |
| User | External | End user who accesses the application through the Load Balancer |

## Flows

**Deployment flow**
1. The developer commits code to Github and pushes container images to Artifact Registry.
2. The developer runs kubectl, which sends the desired state to the API Server.
3. The API Server schedules Pods onto the Nodes.
4. The Nodes pull the images from Artifact Registry and start the Pods.

**Request flow**
1. A user sends a request to the public IP of the Load Balancer.
2. The Load Balancer forwards traffic to the Service.
3. The Service routes the request to one of the Pods on the Nodes.
