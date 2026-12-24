export namespace appmeta {
	
	export class AppInfo {
	    name: string;
	    version: string;
	    platform: string;
	    dataDir: string;
	    dbPath: string;
	    logsDir: string;
	    schemaVersion: number;
	    dbOk: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.platform = source["platform"];
	        this.dataDir = source["dataDir"];
	        this.dbPath = source["dbPath"];
	        this.logsDir = source["logsDir"];
	        this.schemaVersion = source["schemaVersion"];
	        this.dbOk = source["dbOk"];
	    }
	}
	export class HealthResult {
	    status: string;
	    version: string;
	    dbOk: boolean;
	    schemaVersion: number;
	    platform: string;
	    time: string;
	
	    static createFrom(source: any = {}) {
	        return new HealthResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.version = source["version"];
	        this.dbOk = source["dbOk"];
	        this.schemaVersion = source["schemaVersion"];
	        this.platform = source["platform"];
	        this.time = source["time"];
	    }
	}

}

export namespace auth {
	
	export class StatusResult {
	    needsSetup: boolean;
	    authenticated: boolean;
	    username: string;
	
	    static createFrom(source: any = {}) {
	        return new StatusResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.needsSetup = source["needsSetup"];
	        this.authenticated = source["authenticated"];
	        this.username = source["username"];
	    }
	}

}

export namespace projects {
	
	export class AIStatus {
	    tasks: number;
	    running: number;
	    waitingApproval: number;
	    completed: number;
	
	    static createFrom(source: any = {}) {
	        return new AIStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tasks = source["tasks"];
	        this.running = source["running"];
	        this.waitingApproval = source["waitingApproval"];
	        this.completed = source["completed"];
	    }
	}
	export class Activity {
	    id: string;
	    actor: string;
	    action: string;
	    entityType: string;
	    entityId: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Activity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.actor = source["actor"];
	        this.action = source["action"];
	        this.entityType = source["entityType"];
	        this.entityId = source["entityId"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class ArchitectureStatus {
	    decisions: number;
	    locked: number;
	
	    static createFrom(source: any = {}) {
	        return new ArchitectureStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.decisions = source["decisions"];
	        this.locked = source["locked"];
	    }
	}
	export class BackendStatus {
	    endpoints: number;
	    bindings: number;
	    connectedBindings: number;
	
	    static createFrom(source: any = {}) {
	        return new BackendStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.endpoints = source["endpoints"];
	        this.bindings = source["bindings"];
	        this.connectedBindings = source["connectedBindings"];
	    }
	}
	export class GitStatus {
	    repositories: number;
	    commits: number;
	
	    static createFrom(source: any = {}) {
	        return new GitStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repositories = source["repositories"];
	        this.commits = source["commits"];
	    }
	}
	export class UIUXStatus {
	    pages: number;
	    nodes: number;
	    missingNodeKeys: number;
	
	    static createFrom(source: any = {}) {
	        return new UIUXStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pages = source["pages"];
	        this.nodes = source["nodes"];
	        this.missingNodeKeys = source["missingNodeKeys"];
	    }
	}
	export class DesignSystemStatus {
	    tokens: number;
	    components: number;
	
	    static createFrom(source: any = {}) {
	        return new DesignSystemStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tokens = source["tokens"];
	        this.components = source["components"];
	    }
	}
	export class ProgressItem {
	    key: string;
	    weight: number;
	    achieved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProgressItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.weight = source["weight"];
	        this.achieved = source["achieved"];
	    }
	}
	export class DashboardSummary {
	    activeProjects: number;
	    overallProgress: number;
	    checklist: ProgressItem[];
	    architecture: ArchitectureStatus;
	    designSystem: DesignSystemStatus;
	    uiux: UIUXStatus;
	    backend: BackendStatus;
	    ai: AIStatus;
	    git: GitStatus;
	    recentActivities: Activity[];
	    openIssues: number;
	
	    static createFrom(source: any = {}) {
	        return new DashboardSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.activeProjects = source["activeProjects"];
	        this.overallProgress = source["overallProgress"];
	        this.checklist = this.convertValues(source["checklist"], ProgressItem);
	        this.architecture = this.convertValues(source["architecture"], ArchitectureStatus);
	        this.designSystem = this.convertValues(source["designSystem"], DesignSystemStatus);
	        this.uiux = this.convertValues(source["uiux"], UIUXStatus);
	        this.backend = this.convertValues(source["backend"], BackendStatus);
	        this.ai = this.convertValues(source["ai"], AIStatus);
	        this.git = this.convertValues(source["git"], GitStatus);
	        this.recentActivities = this.convertValues(source["recentActivities"], Activity);
	        this.openIssues = source["openIssues"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Folder {
	    id: string;
	    projectId: string;
	    path: string;
	    kind: string;
	    isActive: boolean;
	    isNetwork: boolean;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Folder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.isActive = source["isActive"];
	        this.isNetwork = source["isNetwork"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	
	
	export class Project {
	    id: string;
	    userId: string;
	    name: string;
	    description: string;
	    status: string;
	    templateId: string;
	    templateKey: string;
	    templateName: string;
	    deletedAt: string;
	    createdAt: string;
	    updatedAt: string;
	    folder?: Folder;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.userId = source["userId"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.status = source["status"];
	        this.templateId = source["templateId"];
	        this.templateKey = source["templateKey"];
	        this.templateName = source["templateName"];
	        this.deletedAt = source["deletedAt"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.folder = this.convertValues(source["folder"], Folder);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProjectDetail {
	    project: Project;
	    settings: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new ProjectDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.project = this.convertValues(source["project"], Project);
	        this.settings = source["settings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProjectInput {
	    name: string;
	    description: string;
	    templateKey: string;
	    folderMode: string;
	    folderPath: string;
	
	    static createFrom(source: any = {}) {
	        return new ProjectInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.templateKey = source["templateKey"];
	        this.folderMode = source["folderMode"];
	        this.folderPath = source["folderPath"];
	    }
	}
	export class ProjectUpdateInput {
	    name: string;
	    description: string;
	
	    static createFrom(source: any = {}) {
	        return new ProjectUpdateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	    }
	}
	export class ScanResult {
	    files: number;
	    changed: number;
	    added: number;
	    removed: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = source["files"];
	        this.changed = source["changed"];
	        this.added = source["added"];
	        this.removed = source["removed"];
	    }
	}
	export class Template {
	    id: string;
	    templateKey: string;
	    name: string;
	    description: string;
	    kind: string;
	    stackNote: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Template(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.templateKey = source["templateKey"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.kind = source["kind"];
	        this.stackNote = source["stackNote"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class TemplateInput {
	    name: string;
	    description: string;
	    stackNote: string;
	    fromProjectId: string;
	
	    static createFrom(source: any = {}) {
	        return new TemplateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.stackNote = source["stackNote"];
	        this.fromProjectId = source["fromProjectId"];
	    }
	}

}

