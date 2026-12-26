export namespace agent {
	
	export class AgentTaskInput {
	    instruction: string;
	    permissionLevel: number;
	    engineId: string;
	    providerId: string;
	    modelId: string;
	    prepareBranch?: boolean;
	    maxIterations?: number;
	
	    static createFrom(source: any = {}) {
	        return new AgentTaskInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.instruction = source["instruction"];
	        this.permissionLevel = source["permissionLevel"];
	        this.engineId = source["engineId"];
	        this.providerId = source["providerId"];
	        this.modelId = source["modelId"];
	        this.prepareBranch = source["prepareBranch"];
	        this.maxIterations = source["maxIterations"];
	    }
	}
	export class Capabilities {
	    engineId: string;
	    displayName: string;
	    streaming: boolean;
	    toolEvents: boolean;
	    fileChanges: boolean;
	    terminal: boolean;
	    git: boolean;
	    available: boolean;
	    unavailableReason?: string;
	
	    static createFrom(source: any = {}) {
	        return new Capabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engineId = source["engineId"];
	        this.displayName = source["displayName"];
	        this.streaming = source["streaming"];
	        this.toolEvents = source["toolEvents"];
	        this.fileChanges = source["fileChanges"];
	        this.terminal = source["terminal"];
	        this.git = source["git"];
	        this.available = source["available"];
	        this.unavailableReason = source["unavailableReason"];
	    }
	}

}

export namespace ai {
	
	export class Health {
	    ok: boolean;
	    message: string;
	    latencyMs: number;
	    testedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Health(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.message = source["message"];
	        this.latencyMs = source["latencyMs"];
	        this.testedAt = source["testedAt"];
	    }
	}
	export class Model {
	    id: string;
	    providerId: string;
	    modelId: string;
	    displayName: string;
	    contextBudget: number;
	    maxOutputTokens: number;
	    supportsJsonSchema: boolean;
	    cost: Record<string, any>;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Model(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.providerId = source["providerId"];
	        this.modelId = source["modelId"];
	        this.displayName = source["displayName"];
	        this.contextBudget = source["contextBudget"];
	        this.maxOutputTokens = source["maxOutputTokens"];
	        this.supportsJsonSchema = source["supportsJsonSchema"];
	        this.cost = source["cost"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class ModelInput {
	    providerId: string;
	    modelId: string;
	    displayName: string;
	    contextBudget: number;
	    maxOutputTokens: number;
	    supportsJsonSchema: boolean;
	    cost: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new ModelInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.providerId = source["providerId"];
	        this.modelId = source["modelId"];
	        this.displayName = source["displayName"];
	        this.contextBudget = source["contextBudget"];
	        this.maxOutputTokens = source["maxOutputTokens"];
	        this.supportsJsonSchema = source["supportsJsonSchema"];
	        this.cost = source["cost"];
	    }
	}
	export class ProjectDefaultModel {
	    set: boolean;
	    model: Model;
	
	    static createFrom(source: any = {}) {
	        return new ProjectDefaultModel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.set = source["set"];
	        this.model = this.convertValues(source["model"], Model);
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
	export class Provider {
	    id: string;
	    kind: string;
	    name: string;
	    baseUrl: string;
	    hasKey: boolean;
	    extra: Record<string, any>;
	    health: Health;
	    lastTestedAt: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Provider(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.baseUrl = source["baseUrl"];
	        this.hasKey = source["hasKey"];
	        this.extra = source["extra"];
	        this.health = this.convertValues(source["health"], Health);
	        this.lastTestedAt = source["lastTestedAt"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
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
	export class ProviderInput {
	    kind: string;
	    name: string;
	    baseUrl: string;
	    apiKey: string;
	    clearKey: boolean;
	    extra: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new ProviderInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.baseUrl = source["baseUrl"];
	        this.apiKey = source["apiKey"];
	        this.clearKey = source["clearKey"];
	        this.extra = source["extra"];
	    }
	}
	export class ProviderModel {
	    id: string;
	    name?: string;
	
	    static createFrom(source: any = {}) {
	        return new ProviderModel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class TestResult {
	    ok: boolean;
	    code: string;
	    latencyMs: number;
	    message: string;
	    testedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new TestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.latencyMs = source["latencyMs"];
	        this.message = source["message"];
	        this.testedAt = source["testedAt"];
	    }
	}

}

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

export namespace architecture {
	
	export class ComparisonDecision {
	    id: string;
	    decisionCode: string;
	    title: string;
	    status: string;
	    version: number;
	
	    static createFrom(source: any = {}) {
	        return new ComparisonDecision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.decisionCode = source["decisionCode"];
	        this.title = source["title"];
	        this.status = source["status"];
	        this.version = source["version"];
	    }
	}
	export class ComparisonField {
	    field: string;
	    values: string[];
	    same: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ComparisonField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field = source["field"];
	        this.values = source["values"];
	        this.same = source["same"];
	    }
	}
	export class Decision {
	    id: string;
	    projectId: string;
	    decisionCode: string;
	    title: string;
	    description: string;
	    rationale: string;
	    alternatives: string[];
	    status: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	    approvedAt: string;
	    lockedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Decision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.decisionCode = source["decisionCode"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.rationale = source["rationale"];
	        this.alternatives = source["alternatives"];
	        this.status = source["status"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.approvedAt = source["approvedAt"];
	        this.lockedAt = source["lockedAt"];
	    }
	}
	export class DecisionComparison {
	    decisions: ComparisonDecision[];
	    fields: ComparisonField[];
	
	    static createFrom(source: any = {}) {
	        return new DecisionComparison(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.decisions = this.convertValues(source["decisions"], ComparisonDecision);
	        this.fields = this.convertValues(source["fields"], ComparisonField);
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
	export class DecisionInput {
	    title: string;
	    description: string;
	    rationale: string;
	    alternatives: string[];
	
	    static createFrom(source: any = {}) {
	        return new DecisionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.description = source["description"];
	        this.rationale = source["rationale"];
	        this.alternatives = source["alternatives"];
	    }
	}
	export class DecisionUpdateInput {
	    title: string;
	    description: string;
	    rationale: string;
	    alternatives: string[];
	
	    static createFrom(source: any = {}) {
	        return new DecisionUpdateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.description = source["description"];
	        this.rationale = source["rationale"];
	        this.alternatives = source["alternatives"];
	    }
	}
	export class Diagram {
	    id: string;
	    projectId: string;
	    title: string;
	    kind: string;
	    source: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Diagram(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.title = source["title"];
	        this.kind = source["kind"];
	        this.source = source["source"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class DiagramInput {
	    title: string;
	    kind: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new DiagramInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.kind = source["kind"];
	        this.source = source["source"];
	    }
	}
	export class Document {
	    id: string;
	    projectId: string;
	    tab: string;
	    version: number;
	    status: string;
	    content: number[];
	    createdAt: string;
	    updatedAt: string;
	    approvedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Document(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.tab = source["tab"];
	        this.version = source["version"];
	        this.status = source["status"];
	        this.content = source["content"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.approvedAt = source["approvedAt"];
	    }
	}
	export class DocumentMessage {
	    id: string;
	    documentId: string;
	    role: string;
	    content: string;
	    meta: Record<string, any>;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new DocumentMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.documentId = source["documentId"];
	        this.role = source["role"];
	        this.content = source["content"];
	        this.meta = source["meta"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class ExportResult {
	    format: string;
	    filename: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format = source["format"];
	        this.filename = source["filename"];
	        this.content = source["content"];
	    }
	}
	export class Message {
	    id: string;
	    projectId: string;
	    sessionId: string;
	    role: string;
	    content: string;
	    meta: Record<string, any>;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.sessionId = source["sessionId"];
	        this.role = source["role"];
	        this.content = source["content"];
	        this.meta = source["meta"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class Module {
	    id: string;
	    projectId: string;
	    name: string;
	    description: string;
	    responsibility: string;
	    dependsOn: string[];
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Module(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.responsibility = source["responsibility"];
	        this.dependsOn = source["dependsOn"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class ModuleInput {
	    name: string;
	    description: string;
	    responsibility: string;
	    dependsOn: string[];
	
	    static createFrom(source: any = {}) {
	        return new ModuleInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.responsibility = source["responsibility"];
	        this.dependsOn = source["dependsOn"];
	    }
	}
	export class RevisionResult {
	    document: Document;
	    userMessage: DocumentMessage;
	    assistantMessage: DocumentMessage;
	    taskId: string;
	
	    static createFrom(source: any = {}) {
	        return new RevisionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.document = this.convertValues(source["document"], Document);
	        this.userMessage = this.convertValues(source["userMessage"], DocumentMessage);
	        this.assistantMessage = this.convertValues(source["assistantMessage"], DocumentMessage);
	        this.taskId = source["taskId"];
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

export namespace backend {
	
	export class Binding {
	    id: string;
	    projectId: string;
	    nodeId: string;
	    nodeKey: string;
	    nodeTag: string;
	    nodeLabel: string;
	    pageId: string;
	    pageName: string;
	    endpointId: string;
	    endpointMethod: string;
	    endpointRoute: string;
	    endpointStatus: string;
	    requestSchemaJson: string;
	    responseSchemaJson: string;
	    dbMappingJson: string;
	    validationJson: string;
	    errorHandlingJson: string;
	    status: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Binding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.nodeId = source["nodeId"];
	        this.nodeKey = source["nodeKey"];
	        this.nodeTag = source["nodeTag"];
	        this.nodeLabel = source["nodeLabel"];
	        this.pageId = source["pageId"];
	        this.pageName = source["pageName"];
	        this.endpointId = source["endpointId"];
	        this.endpointMethod = source["endpointMethod"];
	        this.endpointRoute = source["endpointRoute"];
	        this.endpointStatus = source["endpointStatus"];
	        this.requestSchemaJson = source["requestSchemaJson"];
	        this.responseSchemaJson = source["responseSchemaJson"];
	        this.dbMappingJson = source["dbMappingJson"];
	        this.validationJson = source["validationJson"];
	        this.errorHandlingJson = source["errorHandlingJson"];
	        this.status = source["status"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class ResponseSchema {
	    id: string;
	    projectId: string;
	    endpointId: string;
	    bindingId: string;
	    name: string;
	    schemaJson: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ResponseSchema(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.endpointId = source["endpointId"];
	        this.bindingId = source["bindingId"];
	        this.name = source["name"];
	        this.schemaJson = source["schemaJson"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class ValidationRule {
	    id: string;
	    projectId: string;
	    bindingId: string;
	    endpointId: string;
	    field: string;
	    rule: string;
	    value: string;
	    message: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ValidationRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.bindingId = source["bindingId"];
	        this.endpointId = source["endpointId"];
	        this.field = source["field"];
	        this.rule = source["rule"];
	        this.value = source["value"];
	        this.message = source["message"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class BindingDetail {
	    binding: Binding;
	    validationRules: ValidationRule[];
	    responseSchemas: ResponseSchema[];
	
	    static createFrom(source: any = {}) {
	        return new BindingDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.binding = this.convertValues(source["binding"], Binding);
	        this.validationRules = this.convertValues(source["validationRules"], ValidationRule);
	        this.responseSchemas = this.convertValues(source["responseSchemas"], ResponseSchema);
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
	export class BindingInput {
	    nodeId: string;
	    endpointId: string;
	    requestSchemaJson: string;
	    responseSchemaJson: string;
	    dbMappingJson: string;
	    validationJson: string;
	    errorHandlingJson: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new BindingInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodeId = source["nodeId"];
	        this.endpointId = source["endpointId"];
	        this.requestSchemaJson = source["requestSchemaJson"];
	        this.responseSchemaJson = source["responseSchemaJson"];
	        this.dbMappingJson = source["dbMappingJson"];
	        this.validationJson = source["validationJson"];
	        this.errorHandlingJson = source["errorHandlingJson"];
	        this.status = source["status"];
	    }
	}
	export class Column {
	    id: string;
	    projectId: string;
	    schemaId: string;
	    name: string;
	    dataType: string;
	    nullable: boolean;
	    locked: boolean;
	    notes: string;
	    position: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Column(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.schemaId = source["schemaId"];
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.nullable = source["nullable"];
	        this.locked = source["locked"];
	        this.notes = source["notes"];
	        this.position = source["position"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class ColumnInput {
	    name: string;
	    dataType: string;
	    nullable: boolean;
	    locked: boolean;
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new ColumnInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.nullable = source["nullable"];
	        this.locked = source["locked"];
	        this.notes = source["notes"];
	    }
	}
	export class Endpoint {
	    id: string;
	    projectId: string;
	    method: string;
	    route: string;
	    summary: string;
	    description: string;
	    authRulesJson: string;
	    status: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Endpoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.method = source["method"];
	        this.route = source["route"];
	        this.summary = source["summary"];
	        this.description = source["description"];
	        this.authRulesJson = source["authRulesJson"];
	        this.status = source["status"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class EndpointInput {
	    method: string;
	    route: string;
	    summary: string;
	    description: string;
	    authRulesJson: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new EndpointInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.route = source["route"];
	        this.summary = source["summary"];
	        this.description = source["description"];
	        this.authRulesJson = source["authRulesJson"];
	        this.status = source["status"];
	    }
	}
	
	export class ResponseSchemaInput {
	    id: string;
	    endpointId: string;
	    bindingId: string;
	    name: string;
	    schemaJson: string;
	
	    static createFrom(source: any = {}) {
	        return new ResponseSchemaInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.endpointId = source["endpointId"];
	        this.bindingId = source["bindingId"];
	        this.name = source["name"];
	        this.schemaJson = source["schemaJson"];
	    }
	}
	export class RuleInput {
	    id: string;
	    bindingId: string;
	    endpointId: string;
	    field: string;
	    rule: string;
	    value: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new RuleInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.bindingId = source["bindingId"];
	        this.endpointId = source["endpointId"];
	        this.field = source["field"];
	        this.rule = source["rule"];
	        this.value = source["value"];
	        this.message = source["message"];
	    }
	}
	export class Schema {
	    id: string;
	    projectId: string;
	    tableName: string;
	    description: string;
	    columns: Column[];
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Schema(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.tableName = source["tableName"];
	        this.description = source["description"];
	        this.columns = this.convertValues(source["columns"], Column);
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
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
	export class SchemaInput {
	    id: string;
	    tableName: string;
	    description: string;
	    columns: ColumnInput[];
	
	    static createFrom(source: any = {}) {
	        return new SchemaInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.tableName = source["tableName"];
	        this.description = source["description"];
	        this.columns = this.convertValues(source["columns"], ColumnInput);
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
	export class TestRequest {
	    method: string;
	    url: string;
	    headers: Record<string, string>;
	    body: string;
	    bindingId: string;
	
	    static createFrom(source: any = {}) {
	        return new TestRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.body = source["body"];
	        this.bindingId = source["bindingId"];
	    }
	}
	export class TestResult {
	    status: number;
	    headers: Record<string, string>;
	    body: string;
	    durationMs: number;
	    sizeBytes: number;
	    truncated: boolean;
	    mock: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.headers = source["headers"];
	        this.body = source["body"];
	        this.durationMs = source["durationMs"];
	        this.sizeBytes = source["sizeBytes"];
	        this.truncated = source["truncated"];
	        this.mock = source["mock"];
	    }
	}

}

export namespace backup {
	
	export class Item {
	    file: string;
	    kind: string;
	    createdAt: string;
	    appVersion: string;
	    schemaVersion: number;
	    sha256: string;
	    sizeBytes: number;
	    projectCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.kind = source["kind"];
	        this.createdAt = source["createdAt"];
	        this.appVersion = source["appVersion"];
	        this.schemaVersion = source["schemaVersion"];
	        this.sha256 = source["sha256"];
	        this.sizeBytes = source["sizeBytes"];
	        this.projectCount = source["projectCount"];
	    }
	}
	export class Validation {
	    path: string;
	    file: string;
	    kind: string;
	    appVersion: string;
	    schemaVersion: number;
	    latestSchemaVersion: number;
	    projectCount: number;
	    sizeBytes: number;
	    sha256: string;
	    createdAt: string;
	    manifestMatched: boolean;
	    integrityOk: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Validation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.file = source["file"];
	        this.kind = source["kind"];
	        this.appVersion = source["appVersion"];
	        this.schemaVersion = source["schemaVersion"];
	        this.latestSchemaVersion = source["latestSchemaVersion"];
	        this.projectCount = source["projectCount"];
	        this.sizeBytes = source["sizeBytes"];
	        this.sha256 = source["sha256"];
	        this.createdAt = source["createdAt"];
	        this.manifestMatched = source["manifestMatched"];
	        this.integrityOk = source["integrityOk"];
	    }
	}
	export class RestoreResult {
	    restoredFrom: string;
	    preRestoreBackup: Item;
	    validation: Validation;
	    projectCount: number;
	    schemaVersion: number;
	    providersKeyInvalid: string[];
	    reloginRequired: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RestoreResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.restoredFrom = source["restoredFrom"];
	        this.preRestoreBackup = this.convertValues(source["preRestoreBackup"], Item);
	        this.validation = this.convertValues(source["validation"], Validation);
	        this.projectCount = source["projectCount"];
	        this.schemaVersion = source["schemaVersion"];
	        this.providersKeyInvalid = source["providersKeyInvalid"];
	        this.reloginRequired = source["reloginRequired"];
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
	export class Settings {
	    autoEnabled: boolean;
	    intervalHours: number;
	    retention: number;
	    folder: string;
	    lastAutoAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoEnabled = source["autoEnabled"];
	        this.intervalHours = source["intervalHours"];
	        this.retention = source["retention"];
	        this.folder = source["folder"];
	        this.lastAutoAt = source["lastAutoAt"];
	    }
	}
	export class SettingsInput {
	    autoEnabled: boolean;
	    intervalHours: number;
	    retention: number;
	
	    static createFrom(source: any = {}) {
	        return new SettingsInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoEnabled = source["autoEnabled"];
	        this.intervalHours = source["intervalHours"];
	        this.retention = source["retention"];
	    }
	}

}

export namespace convert {
	
	export class Step {
	    id: string;
	    step: string;
	    position: number;
	    status: string;
	    summary?: Record<string, any>;
	    errorCode: string;
	    errorMessage: string;
	    startedAt: string;
	    finishedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Step(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.step = source["step"];
	        this.position = source["position"];
	        this.status = source["status"];
	        this.summary = source["summary"];
	        this.errorCode = source["errorCode"];
	        this.errorMessage = source["errorMessage"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	    }
	}
	export class Conversion {
	    id: string;
	    projectId: string;
	    sourceKind: string;
	    sourceRef: string;
	    sourceBranch: string;
	    targetPath: string;
	    status: string;
	    startedAt: string;
	    finishedAt: string;
	    createdAt: string;
	    updatedAt: string;
	    steps: Step[];
	    pointerCounts: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new Conversion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.sourceKind = source["sourceKind"];
	        this.sourceRef = source["sourceRef"];
	        this.sourceBranch = source["sourceBranch"];
	        this.targetPath = source["targetPath"];
	        this.status = source["status"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.steps = this.convertValues(source["steps"], Step);
	        this.pointerCounts = source["pointerCounts"];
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
	export class Pointer {
	    id: string;
	    module: string;
	    entityType: string;
	    entityId: string;
	    relPath: string;
	    lineStart: number;
	    lineEnd: number;
	    symbol: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Pointer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.module = source["module"];
	        this.entityType = source["entityType"];
	        this.entityId = source["entityId"];
	        this.relPath = source["relPath"];
	        this.lineStart = source["lineStart"];
	        this.lineEnd = source["lineEnd"];
	        this.symbol = source["symbol"];
	        this.note = source["note"];
	    }
	}
	export class StartInput {
	    sourceKind: string;
	    name: string;
	    description: string;
	    gitUrl: string;
	    gitBranch: string;
	    sourcePath: string;
	    targetPath: string;
	
	    static createFrom(source: any = {}) {
	        return new StartInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourceKind = source["sourceKind"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.gitUrl = source["gitUrl"];
	        this.gitBranch = source["gitBranch"];
	        this.sourcePath = source["sourcePath"];
	        this.targetPath = source["targetPath"];
	    }
	}
	export class StartResult {
	    project: projects.Project;
	    conversion: Conversion;
	
	    static createFrom(source: any = {}) {
	        return new StartResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.project = this.convertValues(source["project"], projects.Project);
	        this.conversion = this.convertValues(source["conversion"], Conversion);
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

}

export namespace debugx {
	
	export class DebugLog {
	    id: string;
	    projectId: string;
	    pageId: string;
	    nodeKey: string;
	    taskId: string;
	    severity: string;
	    source: string;
	    message: string;
	    stackTrace: string;
	    metaJson: string;
	    resolutionStatus: string;
	    occurrences: number;
	    createdAt: string;
	    updatedAt: string;
	    resolvedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new DebugLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.pageId = source["pageId"];
	        this.nodeKey = source["nodeKey"];
	        this.taskId = source["taskId"];
	        this.severity = source["severity"];
	        this.source = source["source"];
	        this.message = source["message"];
	        this.stackTrace = source["stackTrace"];
	        this.metaJson = source["metaJson"];
	        this.resolutionStatus = source["resolutionStatus"];
	        this.occurrences = source["occurrences"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.resolvedAt = source["resolvedAt"];
	    }
	}
	export class ErrorFilter {
	    status: string;
	    severity: string;
	    pageId: string;
	    nodeKey: string;
	
	    static createFrom(source: any = {}) {
	        return new ErrorFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.severity = source["severity"];
	        this.pageId = source["pageId"];
	        this.nodeKey = source["nodeKey"];
	    }
	}
	export class ErrorInput {
	    pageId: string;
	    nodeKey: string;
	    taskId: string;
	    severity: string;
	    source: string;
	    message: string;
	    stackTrace: string;
	    metaJson: string;
	
	    static createFrom(source: any = {}) {
	        return new ErrorInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pageId = source["pageId"];
	        this.nodeKey = source["nodeKey"];
	        this.taskId = source["taskId"];
	        this.severity = source["severity"];
	        this.source = source["source"];
	        this.message = source["message"];
	        this.stackTrace = source["stackTrace"];
	        this.metaJson = source["metaJson"];
	    }
	}

}

export namespace design {
	
	export class ComponentSpec {
	    dimensions: string;
	    states: string[];
	    events: string[];
	    accessibility: string;
	
	    static createFrom(source: any = {}) {
	        return new ComponentSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dimensions = source["dimensions"];
	        this.states = source["states"];
	        this.events = source["events"];
	        this.accessibility = source["accessibility"];
	    }
	}
	export class Builtin {
	    key: string;
	    category: string;
	    variant: string;
	    name: string;
	    description: string;
	    tailwindClasses: string;
	    tokens: string[];
	    spec: ComponentSpec;
	
	    static createFrom(source: any = {}) {
	        return new Builtin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.category = source["category"];
	        this.variant = source["variant"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.tokens = source["tokens"];
	        this.spec = this.convertValues(source["spec"], ComponentSpec);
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
	export class Component {
	    id: string;
	    projectId: string;
	    componentKey: string;
	    name: string;
	    category: string;
	    description: string;
	    htmlTemplate: string;
	    css: string;
	    tailwindClasses: string;
	    spec: ComponentSpec;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Component(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.componentKey = source["componentKey"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.description = source["description"];
	        this.htmlTemplate = source["htmlTemplate"];
	        this.css = source["css"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.spec = this.convertValues(source["spec"], ComponentSpec);
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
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
	export class ComponentInput {
	    name: string;
	    category: string;
	    variant: string;
	    description: string;
	    htmlTemplate: string;
	    css: string;
	    tailwindClasses: string;
	    spec: ComponentSpec;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new ComponentInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.category = source["category"];
	        this.variant = source["variant"];
	        this.description = source["description"];
	        this.htmlTemplate = source["htmlTemplate"];
	        this.css = source["css"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.spec = this.convertValues(source["spec"], ComponentSpec);
	        this.note = source["note"];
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
	export class ComponentSnapshot {
	    componentKey: string;
	    name: string;
	    category: string;
	    description: string;
	    htmlTemplate: string;
	    css: string;
	    tailwindClasses: string;
	    spec: ComponentSpec;
	
	    static createFrom(source: any = {}) {
	        return new ComponentSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.componentKey = source["componentKey"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.description = source["description"];
	        this.htmlTemplate = source["htmlTemplate"];
	        this.css = source["css"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.spec = this.convertValues(source["spec"], ComponentSpec);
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
	
	export class ComponentUpdateInput {
	    name: string;
	    category: string;
	    description: string;
	    htmlTemplate: string;
	    css: string;
	    tailwindClasses: string;
	    spec: ComponentSpec;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new ComponentUpdateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.category = source["category"];
	        this.description = source["description"];
	        this.htmlTemplate = source["htmlTemplate"];
	        this.css = source["css"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.spec = this.convertValues(source["spec"], ComponentSpec);
	        this.note = source["note"];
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
	export class ComponentVersion {
	    id: string;
	    componentId: string;
	    version: number;
	    note: string;
	    author: string;
	    createdAt: string;
	    snapshot: ComponentSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new ComponentVersion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.componentId = source["componentId"];
	        this.version = source["version"];
	        this.note = source["note"];
	        this.author = source["author"];
	        this.createdAt = source["createdAt"];
	        this.snapshot = this.convertValues(source["snapshot"], ComponentSnapshot);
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
	export class Token {
	    id: string;
	    projectId: string;
	    category: string;
	    tokenKey: string;
	    value: string;
	    notes: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Token(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.category = source["category"];
	        this.tokenKey = source["tokenKey"];
	        this.value = source["value"];
	        this.notes = source["notes"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class TokenInput {
	    category: string;
	    tokenKey: string;
	    value: string;
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new TokenInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.category = source["category"];
	        this.tokenKey = source["tokenKey"];
	        this.value = source["value"];
	        this.notes = source["notes"];
	    }
	}

}

export namespace exportx {
	
	export class Conflict {
	    entity: string;
	    value: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Conflict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entity = source["entity"];
	        this.value = source["value"];
	        this.reason = source["reason"];
	    }
	}
	export class ProjectMeta {
	    name: string;
	    description: string;
	    template_key?: string;
	    settings?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new ProjectMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.template_key = source["template_key"];
	        this.settings = source["settings"];
	    }
	}
	export class ImportPreview {
	    sourcePath: string;
	    fileName: string;
	    format: string;
	    formatVersion: number;
	    appVersion: string;
	    exportedAt: string;
	    project: ProjectMeta;
	    sections: string[];
	    counts: Record<string, number>;
	    tableCounts?: Record<string, number>;
	    warnings: string[];
	    conflicts: Conflict[];
	    importable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourcePath = source["sourcePath"];
	        this.fileName = source["fileName"];
	        this.format = source["format"];
	        this.formatVersion = source["formatVersion"];
	        this.appVersion = source["appVersion"];
	        this.exportedAt = source["exportedAt"];
	        this.project = this.convertValues(source["project"], ProjectMeta);
	        this.sections = source["sections"];
	        this.counts = source["counts"];
	        this.tableCounts = source["tableCounts"];
	        this.warnings = source["warnings"];
	        this.conflicts = this.convertValues(source["conflicts"], Conflict);
	        this.importable = source["importable"];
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
	export class ImportResult {
	    projectId: string;
	    projectName: string;
	    status: string;
	    sections: string[];
	    counts: Record<string, number>;
	    warnings: string[];
	    reindexed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.status = source["status"];
	        this.sections = source["sections"];
	        this.counts = source["counts"];
	        this.warnings = source["warnings"];
	        this.reindexed = source["reindexed"];
	    }
	}

}

export namespace features {
	
	export class ArchitectureAiRequest {
	    action: string;
	    messageId: string;
	    instruction: string;
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new ArchitectureAiRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.messageId = source["messageId"];
	        this.instruction = source["instruction"];
	        this.language = source["language"];
	    }
	}
	export class BindingAiRequest {
	    nodeId: string;
	    instruction: string;
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new BindingAiRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodeId = source["nodeId"];
	        this.instruction = source["instruction"];
	        this.language = source["language"];
	    }
	}
	export class ChatResult {
	    taskId: string;
	    userMessage: architecture.Message;
	    assistantMessage: architecture.Message;
	    usage: providers.Usage;
	    docsSyncError?: string;
	
	    static createFrom(source: any = {}) {
	        return new ChatResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.taskId = source["taskId"];
	        this.userMessage = this.convertValues(source["userMessage"], architecture.Message);
	        this.assistantMessage = this.convertValues(source["assistantMessage"], architecture.Message);
	        this.usage = this.convertValues(source["usage"], providers.Usage);
	        this.docsSyncError = source["docsSyncError"];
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
	export class DesignAiRequest {
	    instruction: string;
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new DesignAiRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.instruction = source["instruction"];
	        this.language = source["language"];
	    }
	}
	export class Proposal {
	    id: string;
	    projectId: string;
	    taskId: string;
	    type: string;
	    schemaName: string;
	    sourceRef: string;
	    title: string;
	    payload: Record<string, any>;
	    raw?: string;
	    status: string;
	    createdAt: string;
	    decidedAt: string;
	    decidedNote: string;
	    appliedSummary: string;
	    preview?: any;
	
	    static createFrom(source: any = {}) {
	        return new Proposal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.taskId = source["taskId"];
	        this.type = source["type"];
	        this.schemaName = source["schemaName"];
	        this.sourceRef = source["sourceRef"];
	        this.title = source["title"];
	        this.payload = source["payload"];
	        this.raw = source["raw"];
	        this.status = source["status"];
	        this.createdAt = source["createdAt"];
	        this.decidedAt = source["decidedAt"];
	        this.decidedNote = source["decidedNote"];
	        this.appliedSummary = source["appliedSummary"];
	        this.preview = source["preview"];
	    }
	}
	export class GenerationResult {
	    taskId: string;
	    valid: boolean;
	    raw: string;
	    errors: string[];
	    attempts: number;
	    proposals: Proposal[];
	    data?: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new GenerationResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.taskId = source["taskId"];
	        this.valid = source["valid"];
	        this.raw = source["raw"];
	        this.errors = source["errors"];
	        this.attempts = source["attempts"];
	        this.proposals = this.convertValues(source["proposals"], Proposal);
	        this.data = source["data"];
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
	export class FixResult {
	    result: GenerationResult;
	    proposal?: Proposal;
	
	    static createFrom(source: any = {}) {
	        return new FixResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.result = this.convertValues(source["result"], GenerationResult);
	        this.proposal = this.convertValues(source["proposal"], Proposal);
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
	
	export class IdeaAiRequest {
	    action: string;
	    instruction: string;
	    requirementId: string;
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new IdeaAiRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.instruction = source["instruction"];
	        this.requirementId = source["requirementId"];
	        this.language = source["language"];
	    }
	}
	
	export class ProposalFilter {
	    status: string;
	    type: string;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new ProposalFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.type = source["type"];
	        this.limit = source["limit"];
	    }
	}
	export class Status {
	    projectId: string;
	    configured: boolean;
	    reason: string;
	    providerCount: number;
	    modelCount: number;
	    defaultModel?: ai.Model;
	    defaultProviderName?: string;
	    designVersion: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.configured = source["configured"];
	        this.reason = source["reason"];
	        this.providerCount = source["providerCount"];
	        this.modelCount = source["modelCount"];
	        this.defaultModel = this.convertValues(source["defaultModel"], ai.Model);
	        this.defaultProviderName = source["defaultProviderName"];
	        this.designVersion = source["designVersion"];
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
	export class UiPageAiRequest {
	    action: string;
	    pageId: string;
	    nodeKey: string;
	    description: string;
	    name: string;
	    route: string;
	    instruction: string;
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new UiPageAiRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.pageId = source["pageId"];
	        this.nodeKey = source["nodeKey"];
	        this.description = source["description"];
	        this.name = source["name"];
	        this.route = source["route"];
	        this.instruction = source["instruction"];
	        this.language = source["language"];
	    }
	}

}

export namespace gitx {
	
	export class Branch {
	    name: string;
	    current: boolean;
	    commit: string;
	
	    static createFrom(source: any = {}) {
	        return new Branch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.current = source["current"];
	        this.commit = source["commit"];
	    }
	}
	export class Commit {
	    hash: string;
	    shortHash: string;
	    author: string;
	    email: string;
	    date: string;
	    subject: string;
	
	    static createFrom(source: any = {}) {
	        return new Commit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.author = source["author"];
	        this.email = source["email"];
	        this.date = source["date"];
	        this.subject = source["subject"];
	    }
	}
	export class CommitResult {
	    hash: string;
	    shortHash: string;
	    branch: string;
	    subject: string;
	
	    static createFrom(source: any = {}) {
	        return new CommitResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.branch = source["branch"];
	        this.subject = source["subject"];
	    }
	}
	export class DiffResult {
	    staged: boolean;
	    ref: string;
	    path: string;
	    text: string;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiffResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.staged = source["staged"];
	        this.ref = source["ref"];
	        this.path = source["path"];
	        this.text = source["text"];
	        this.truncated = source["truncated"];
	    }
	}
	export class FileChange {
	    path: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new FileChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.status = source["status"];
	    }
	}
	export class MergeResult {
	    branch: string;
	    strategy: string;
	    merged: boolean;
	    conflicted: boolean;
	    conflicts: string[];
	    commit: string;
	
	    static createFrom(source: any = {}) {
	        return new MergeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.strategy = source["strategy"];
	        this.merged = source["merged"];
	        this.conflicted = source["conflicted"];
	        this.conflicts = source["conflicts"];
	        this.commit = source["commit"];
	    }
	}
	export class RepoStatus {
	    projectId: string;
	    workspacePath: string;
	    isNetwork: boolean;
	    isRepo: boolean;
	    branch: string;
	    hasCommits: boolean;
	    clean: boolean;
	    ahead: number;
	    behind: number;
	    staged: FileChange[];
	    unstaged: FileChange[];
	    untracked: string[];
	    conflicts: string[];
	
	    static createFrom(source: any = {}) {
	        return new RepoStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.workspacePath = source["workspacePath"];
	        this.isNetwork = source["isNetwork"];
	        this.isRepo = source["isRepo"];
	        this.branch = source["branch"];
	        this.hasCommits = source["hasCommits"];
	        this.clean = source["clean"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.staged = this.convertValues(source["staged"], FileChange);
	        this.unstaged = this.convertValues(source["unstaged"], FileChange);
	        this.untracked = source["untracked"];
	        this.conflicts = source["conflicts"];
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
	export class RevertResult {
	    revertedHash: string;
	    newHead: string;
	    summary: string;
	    conflicted: boolean;
	    conflicts: string[];
	
	    static createFrom(source: any = {}) {
	        return new RevertResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revertedHash = source["revertedHash"];
	        this.newHead = source["newHead"];
	        this.summary = source["summary"];
	        this.conflicted = source["conflicted"];
	        this.conflicts = source["conflicts"];
	    }
	}
	export class Tag {
	    name: string;
	    message: string;
	    commit: string;
	
	    static createFrom(source: any = {}) {
	        return new Tag(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.message = source["message"];
	        this.commit = source["commit"];
	    }
	}

}

export namespace idea {
	
	export class AcceptanceCriterion {
	    id: string;
	    projectId: string;
	    requirementId: string;
	    storyId: string;
	    given: string;
	    when: string;
	    then: string;
	    status: string;
	    source: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new AcceptanceCriterion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.requirementId = source["requirementId"];
	        this.storyId = source["storyId"];
	        this.given = source["given"];
	        this.when = source["when"];
	        this.then = source["then"];
	        this.status = source["status"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class AcceptanceCriterionInput {
	    requirementId: string;
	    storyId: string;
	    given: string;
	    when: string;
	    then: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new AcceptanceCriterionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requirementId = source["requirementId"];
	        this.storyId = source["storyId"];
	        this.given = source["given"];
	        this.when = source["when"];
	        this.then = source["then"];
	        this.source = source["source"];
	    }
	}
	export class AcceptanceCriterionUpdateInput {
	    requirementId: string;
	    storyId: string;
	    given: string;
	    when: string;
	    then: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new AcceptanceCriterionUpdateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requirementId = source["requirementId"];
	        this.storyId = source["storyId"];
	        this.given = source["given"];
	        this.when = source["when"];
	        this.then = source["then"];
	        this.status = source["status"];
	    }
	}
	export class Idea {
	    id: string;
	    projectId: string;
	    whatToBuild: string;
	    problem: string;
	    solution: string;
	    expectedOutcome: string;
	    description: string;
	    targetUsers: string;
	    businessObjectives: string;
	    scope: string;
	    outOfScope: string;
	    constraints: string;
	    assumptions: string;
	    risks: string;
	    functionalRequirements: string;
	    nonFunctionalRequirements: string;
	    status: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Idea(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.whatToBuild = source["whatToBuild"];
	        this.problem = source["problem"];
	        this.solution = source["solution"];
	        this.expectedOutcome = source["expectedOutcome"];
	        this.description = source["description"];
	        this.targetUsers = source["targetUsers"];
	        this.businessObjectives = source["businessObjectives"];
	        this.scope = source["scope"];
	        this.outOfScope = source["outOfScope"];
	        this.constraints = source["constraints"];
	        this.assumptions = source["assumptions"];
	        this.risks = source["risks"];
	        this.functionalRequirements = source["functionalRequirements"];
	        this.nonFunctionalRequirements = source["nonFunctionalRequirements"];
	        this.status = source["status"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class IdeaInput {
	    whatToBuild: string;
	    problem: string;
	    solution: string;
	    expectedOutcome: string;
	    description: string;
	    targetUsers: string;
	    businessObjectives: string;
	    scope: string;
	    outOfScope: string;
	    constraints: string;
	    assumptions: string;
	    risks: string;
	    functionalRequirements: string;
	    nonFunctionalRequirements: string;
	
	    static createFrom(source: any = {}) {
	        return new IdeaInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.whatToBuild = source["whatToBuild"];
	        this.problem = source["problem"];
	        this.solution = source["solution"];
	        this.expectedOutcome = source["expectedOutcome"];
	        this.description = source["description"];
	        this.targetUsers = source["targetUsers"];
	        this.businessObjectives = source["businessObjectives"];
	        this.scope = source["scope"];
	        this.outOfScope = source["outOfScope"];
	        this.constraints = source["constraints"];
	        this.assumptions = source["assumptions"];
	        this.risks = source["risks"];
	        this.functionalRequirements = source["functionalRequirements"];
	        this.nonFunctionalRequirements = source["nonFunctionalRequirements"];
	    }
	}
	export class Requirement {
	    id: string;
	    projectId: string;
	    title: string;
	    description: string;
	    kind: string;
	    status: string;
	    source: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Requirement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class RequirementInput {
	    title: string;
	    description: string;
	    kind: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new RequirementInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.description = source["description"];
	        this.kind = source["kind"];
	        this.source = source["source"];
	    }
	}
	export class RequirementUpdateInput {
	    title: string;
	    description: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new RequirementUpdateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.description = source["description"];
	        this.kind = source["kind"];
	    }
	}
	export class UserStory {
	    id: string;
	    projectId: string;
	    requirementId: string;
	    title: string;
	    asA: string;
	    iWant: string;
	    soThat: string;
	    priority: string;
	    status: string;
	    source: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new UserStory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.requirementId = source["requirementId"];
	        this.title = source["title"];
	        this.asA = source["asA"];
	        this.iWant = source["iWant"];
	        this.soThat = source["soThat"];
	        this.priority = source["priority"];
	        this.status = source["status"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class UserStoryInput {
	    requirementId: string;
	    title: string;
	    asA: string;
	    iWant: string;
	    soThat: string;
	    priority: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new UserStoryInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requirementId = source["requirementId"];
	        this.title = source["title"];
	        this.asA = source["asA"];
	        this.iWant = source["iWant"];
	        this.soThat = source["soThat"];
	        this.priority = source["priority"];
	        this.source = source["source"];
	    }
	}
	export class UserStoryUpdateInput {
	    requirementId: string;
	    title: string;
	    asA: string;
	    iWant: string;
	    soThat: string;
	    priority: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new UserStoryUpdateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requirementId = source["requirementId"];
	        this.title = source["title"];
	        this.asA = source["asA"];
	        this.iWant = source["iWant"];
	        this.soThat = source["soThat"];
	        this.priority = source["priority"];
	        this.status = source["status"];
	    }
	}

}

export namespace knowledge {
	
	export class OverviewItem {
	    entityType: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new OverviewItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entityType = source["entityType"];
	        this.count = source["count"];
	    }
	}
	export class Overview {
	    total: number;
	    items: OverviewItem[];
	
	    static createFrom(source: any = {}) {
	        return new Overview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.items = this.convertValues(source["items"], OverviewItem);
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
	
	export class ReindexResult {
	    total: number;
	    counts: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new ReindexResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.counts = source["counts"];
	    }
	}
	export class SearchHit {
	    id: string;
	    entityType: string;
	    entityId: string;
	    title: string;
	    body: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.entityType = source["entityType"];
	        this.entityId = source["entityId"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.updatedAt = source["updatedAt"];
	    }
	}

}

export namespace localapi {
	
	export class Status {
	    enabled: boolean;
	    running: boolean;
	    host: string;
	    port: number;
	    baseUrl: string;
	    rateLimitPerMinute: number;
	    activeTokens: number;
	    lastError?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.running = source["running"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.baseUrl = source["baseUrl"];
	        this.rateLimitPerMinute = source["rateLimitPerMinute"];
	        this.activeTokens = source["activeTokens"];
	        this.lastError = source["lastError"];
	    }
	}
	export class TokenGenerated {
	    token: string;
	    id: string;
	    label: string;
	    scopes: string;
	    projectId: string;
	    projectName?: string;
	    revokedAt: string;
	    lastUsedAt: string;
	    createdAt: string;
	    tokenMask: string;
	
	    static createFrom(source: any = {}) {
	        return new TokenGenerated(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.id = source["id"];
	        this.label = source["label"];
	        this.scopes = source["scopes"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.revokedAt = source["revokedAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	        this.createdAt = source["createdAt"];
	        this.tokenMask = source["tokenMask"];
	    }
	}
	export class TokenInput {
	    label: string;
	    scopes: string;
	    projectId: string;
	
	    static createFrom(source: any = {}) {
	        return new TokenInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.scopes = source["scopes"];
	        this.projectId = source["projectId"];
	    }
	}
	export class TokenView {
	    id: string;
	    label: string;
	    scopes: string;
	    projectId: string;
	    projectName?: string;
	    revokedAt: string;
	    lastUsedAt: string;
	    createdAt: string;
	    tokenMask: string;
	
	    static createFrom(source: any = {}) {
	        return new TokenView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.scopes = source["scopes"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.revokedAt = source["revokedAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	        this.createdAt = source["createdAt"];
	        this.tokenMask = source["tokenMask"];
	    }
	}

}

export namespace mcp {
	
	export class PermissionUpdate {
	    id: string;
	    label: string;
	    scopes: string;
	    projectId: string;
	
	    static createFrom(source: any = {}) {
	        return new PermissionUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.scopes = source["scopes"];
	        this.projectId = source["projectId"];
	    }
	}
	export class PermissionView {
	    id: string;
	    label: string;
	    scopes: string;
	    projectId: string;
	    projectName?: string;
	    revokedAt: string;
	    lastUsedAt: string;
	    createdAt: string;
	    tokenMask: string;
	
	    static createFrom(source: any = {}) {
	        return new PermissionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.scopes = source["scopes"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.revokedAt = source["revokedAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	        this.createdAt = source["createdAt"];
	        this.tokenMask = source["tokenMask"];
	    }
	}
	export class Status {
	    enabled: boolean;
	    running: boolean;
	    host: string;
	    port: number;
	    url: string;
	    rateLimitPerMinute: number;
	    activeTokens: number;
	    lastError?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.running = source["running"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.url = source["url"];
	        this.rateLimitPerMinute = source["rateLimitPerMinute"];
	        this.activeTokens = source["activeTokens"];
	        this.lastError = source["lastError"];
	    }
	}
	export class TokenGenerated {
	    token: string;
	    permission: PermissionView;
	
	    static createFrom(source: any = {}) {
	        return new TokenGenerated(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.permission = this.convertValues(source["permission"], PermissionView);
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
	export class TokenInput {
	    label: string;
	    scopes: string;
	    projectId: string;
	
	    static createFrom(source: any = {}) {
	        return new TokenInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.scopes = source["scopes"];
	        this.projectId = source["projectId"];
	    }
	}

}

export namespace opencode {
	
	export class Status {
	    enabled: boolean;
	    available: boolean;
	    version: string;
	    verifiedAgainst: string;
	    binaryPath: string;
	    contract: string;
	    unavailableReason?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.available = source["available"];
	        this.version = source["version"];
	        this.verifiedAgainst = source["verifiedAgainst"];
	        this.binaryPath = source["binaryPath"];
	        this.contract = source["contract"];
	        this.unavailableReason = source["unavailableReason"];
	    }
	}

}

export namespace permissions {
	
	export class Action {
	    type: string;
	    projectId: string;
	    taskId?: string;
	    target?: string;
	    params?: Record<string, any>;
	    approvalId?: string;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.projectId = source["projectId"];
	        this.taskId = source["taskId"];
	        this.target = source["target"];
	        this.params = source["params"];
	        this.approvalId = source["approvalId"];
	    }
	}
	export class Approval {
	    id: string;
	    projectId: string;
	    taskId: string;
	    actionType: string;
	    actionHash: string;
	    action: Action;
	    target: string;
	    level: string;
	    risk: string;
	    status: string;
	    requestedAt: string;
	    decidedAt: string;
	    decidedNote: string;
	    expiresAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Approval(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.taskId = source["taskId"];
	        this.actionType = source["actionType"];
	        this.actionHash = source["actionHash"];
	        this.action = this.convertValues(source["action"], Action);
	        this.target = source["target"];
	        this.level = source["level"];
	        this.risk = source["risk"];
	        this.status = source["status"];
	        this.requestedAt = source["requestedAt"];
	        this.decidedAt = source["decidedAt"];
	        this.decidedNote = source["decidedNote"];
	        this.expiresAt = source["expiresAt"];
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
	export class ApprovalFilter {
	    status: string;
	    limit: number;
	    excludePending?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ApprovalFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.limit = source["limit"];
	        this.excludePending = source["excludePending"];
	    }
	}
	export class Policy {
	    maxAutoLevel: number;
	
	    static createFrom(source: any = {}) {
	        return new Policy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxAutoLevel = source["maxAutoLevel"];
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

export namespace providers {
	
	export class Usage {
	    prompt_tokens: number;
	    completion_tokens: number;
	    total_tokens: number;
	
	    static createFrom(source: any = {}) {
	        return new Usage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.prompt_tokens = source["prompt_tokens"];
	        this.completion_tokens = source["completion_tokens"];
	        this.total_tokens = source["total_tokens"];
	    }
	}

}

export namespace tasks {
	
	export class Task {
	    id: string;
	    projectId: string;
	    agentId: string;
	    engine: string;
	    taskType: string;
	    permissionLevel: number;
	    status: string;
	    instruction: string;
	    contextHash: string;
	    contextJson?: string;
	    inputSummary: string;
	    changedFiles: string[];
	    commandHistory: any[];
	    testResults: any[];
	    finalSummary: string;
	    error?: Record<string, any>;
	    createdAt: string;
	    startedAt: string;
	    finishedAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.agentId = source["agentId"];
	        this.engine = source["engine"];
	        this.taskType = source["taskType"];
	        this.permissionLevel = source["permissionLevel"];
	        this.status = source["status"];
	        this.instruction = source["instruction"];
	        this.contextHash = source["contextHash"];
	        this.contextJson = source["contextJson"];
	        this.inputSummary = source["inputSummary"];
	        this.changedFiles = source["changedFiles"];
	        this.commandHistory = source["commandHistory"];
	        this.testResults = source["testResults"];
	        this.finalSummary = source["finalSummary"];
	        this.error = source["error"];
	        this.createdAt = source["createdAt"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class TaskEvent {
	    id: string;
	    projectId: string;
	    taskId: string;
	    seq: number;
	    type: string;
	    payload: Record<string, any>;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new TaskEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.taskId = source["taskId"];
	        this.seq = source["seq"];
	        this.type = source["type"];
	        this.payload = source["payload"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class TaskDetail {
	    task: Task;
	    events: TaskEvent[];
	    approvals: permissions.Approval[];
	
	    static createFrom(source: any = {}) {
	        return new TaskDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.task = this.convertValues(source["task"], Task);
	        this.events = this.convertValues(source["events"], TaskEvent);
	        this.approvals = this.convertValues(source["approvals"], permissions.Approval);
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
	
	export class TaskFilter {
	    status: string;
	    taskType: string;
	    engine: string;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new TaskFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.taskType = source["taskType"];
	        this.engine = source["engine"];
	        this.limit = source["limit"];
	    }
	}
	export class UsageSummary {
	    projectId: string;
	    totalRequests: number;
	    promptTokens: number;
	    completionTokens: number;
	    totalTokens: number;
	    cost: number;
	
	    static createFrom(source: any = {}) {
	        return new UsageSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.totalRequests = source["totalRequests"];
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	        this.cost = source["cost"];
	    }
	}

}

export namespace uiux {
	
	export class FlowTransition {
	    from_node: string;
	    event: string;
	    to_page: string;
	
	    static createFrom(source: any = {}) {
	        return new FlowTransition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from_node = source["from_node"];
	        this.event = source["event"];
	        this.to_page = source["to_page"];
	    }
	}
	export class Interaction {
	    id: string;
	    projectId: string;
	    nodeId: string;
	    event: string;
	    effectType: string;
	    target: string;
	    specJson: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Interaction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.nodeId = source["nodeId"];
	        this.event = source["event"];
	        this.effectType = source["effectType"];
	        this.target = source["target"];
	        this.specJson = source["specJson"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class InteractionInput {
	    event: string;
	    effectType: string;
	    target: string;
	    specJson: string;
	
	    static createFrom(source: any = {}) {
	        return new InteractionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.event = source["event"];
	        this.effectType = source["effectType"];
	        this.target = source["target"];
	        this.specJson = source["specJson"];
	    }
	}
	export class Node {
	    id: string;
	    projectId: string;
	    pageId: string;
	    nodeKey: string;
	    tag: string;
	    label: string;
	    parentId: string;
	    parentKey: string;
	    classes: string;
	    tailwindClasses: string;
	    positionJson: string;
	    specJson: string;
	    createdAt: string;
	    updatedAt: string;
	    lastChangedVersion: number;
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.pageId = source["pageId"];
	        this.nodeKey = source["nodeKey"];
	        this.tag = source["tag"];
	        this.label = source["label"];
	        this.parentId = source["parentId"];
	        this.parentKey = source["parentKey"];
	        this.classes = source["classes"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.positionJson = source["positionJson"];
	        this.specJson = source["specJson"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.lastChangedVersion = source["lastChangedVersion"];
	    }
	}
	export class NodeRelation {
	    id: string;
	    relation: string;
	    fromNodeId: string;
	    fromNodeKey: string;
	    toNodeId: string;
	    toNodeKey: string;
	    direction: string;
	
	    static createFrom(source: any = {}) {
	        return new NodeRelation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.relation = source["relation"];
	        this.fromNodeId = source["fromNodeId"];
	        this.fromNodeKey = source["fromNodeKey"];
	        this.toNodeId = source["toNodeId"];
	        this.toNodeKey = source["toNodeKey"];
	        this.direction = source["direction"];
	    }
	}
	export class NodeSnapshot {
	    nodeKey: string;
	    tag: string;
	    label: string;
	    parentKey: string;
	    classes: string;
	    tailwindClasses: string;
	    positionJson: string;
	    specJson: string;
	
	    static createFrom(source: any = {}) {
	        return new NodeSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodeKey = source["nodeKey"];
	        this.tag = source["tag"];
	        this.label = source["label"];
	        this.parentKey = source["parentKey"];
	        this.classes = source["classes"];
	        this.tailwindClasses = source["tailwindClasses"];
	        this.positionJson = source["positionJson"];
	        this.specJson = source["specJson"];
	    }
	}
	export class NodeState {
	    id: string;
	    projectId: string;
	    nodeId: string;
	    state: string;
	    specJson: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new NodeState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.nodeId = source["nodeId"];
	        this.state = source["state"];
	        this.specJson = source["specJson"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class Page {
	    id: string;
	    projectId: string;
	    name: string;
	    route: string;
	    description: string;
	    layoutJson: string;
	    responsiveRulesJson: string;
	    uxFlow: FlowTransition[];
	    html: string;
	    version: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Page(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.name = source["name"];
	        this.route = source["route"];
	        this.description = source["description"];
	        this.layoutJson = source["layoutJson"];
	        this.responsiveRulesJson = source["responsiveRulesJson"];
	        this.uxFlow = this.convertValues(source["uxFlow"], FlowTransition);
	        this.html = source["html"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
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
	export class PageDetail {
	    page: Page;
	    nodes: Node[];
	    states: NodeState[];
	    interactions: Interaction[];
	
	    static createFrom(source: any = {}) {
	        return new PageDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = this.convertValues(source["page"], Page);
	        this.nodes = this.convertValues(source["nodes"], Node);
	        this.states = this.convertValues(source["states"], NodeState);
	        this.interactions = this.convertValues(source["interactions"], Interaction);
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
	export class PageInput {
	    name: string;
	    route: string;
	    description: string;
	    layoutJson: string;
	    responsiveRulesJson: string;
	    uxFlow: FlowTransition[];
	
	    static createFrom(source: any = {}) {
	        return new PageInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.route = source["route"];
	        this.description = source["description"];
	        this.layoutJson = source["layoutJson"];
	        this.responsiveRulesJson = source["responsiveRulesJson"];
	        this.uxFlow = this.convertValues(source["uxFlow"], FlowTransition);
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
	export class SaveResult {
	    page: Page;
	    version: number;
	    html: string;
	    assignedKeys: string[];
	
	    static createFrom(source: any = {}) {
	        return new SaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = this.convertValues(source["page"], Page);
	        this.version = source["version"];
	        this.html = source["html"];
	        this.assignedKeys = source["assignedKeys"];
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
	export class StateInput {
	    state: string;
	    specJson: string;
	
	    static createFrom(source: any = {}) {
	        return new StateInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.specJson = source["specJson"];
	    }
	}
	export class Version {
	    id: string;
	    projectId: string;
	    pageId: string;
	    version: number;
	    html: string;
	    nodes: NodeSnapshot[];
	    note: string;
	    author: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Version(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.pageId = source["pageId"];
	        this.version = source["version"];
	        this.html = source["html"];
	        this.nodes = this.convertValues(source["nodes"], NodeSnapshot);
	        this.note = source["note"];
	        this.author = source["author"];
	        this.createdAt = source["createdAt"];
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

}

export namespace versioning {
	
	export class Change {
	    entityType: string;
	    entityId: string;
	    changeType: string;
	    summary: string;
	    fields: string[];
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entityType = source["entityType"];
	        this.entityId = source["entityId"];
	        this.changeType = source["changeType"];
	        this.summary = source["summary"];
	        this.fields = source["fields"];
	    }
	}
	export class Snapshot {
	    id: string;
	    projectId: string;
	    note: string;
	    author: string;
	    appVersion: string;
	    hash: string;
	    createdAt: string;
	    counts: Record<string, number>;
	    snapshotJson?: string;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.note = source["note"];
	        this.author = source["author"];
	        this.appVersion = source["appVersion"];
	        this.hash = source["hash"];
	        this.createdAt = source["createdAt"];
	        this.counts = source["counts"];
	        this.snapshotJson = source["snapshotJson"];
	    }
	}
	export class RestoreResult {
	    restoredSnapshotId: string;
	    preRestoreSnapshot: Snapshot;
	    counts: Record<string, number>;
	    restoredAt: string;
	
	    static createFrom(source: any = {}) {
	        return new RestoreResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.restoredSnapshotId = source["restoredSnapshotId"];
	        this.preRestoreSnapshot = this.convertValues(source["preRestoreSnapshot"], Snapshot);
	        this.counts = source["counts"];
	        this.restoredAt = source["restoredAt"];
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
	
	export class SnapshotDiff {
	    projectId: string;
	    fromSnapshotId: string;
	    toSnapshotId: string;
	    fromHash: string;
	    toHash: string;
	    changes: Change[];
	    added: number;
	    removed: number;
	    changed: number;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new SnapshotDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.fromSnapshotId = source["fromSnapshotId"];
	        this.toSnapshotId = source["toSnapshotId"];
	        this.fromHash = source["fromHash"];
	        this.toHash = source["toHash"];
	        this.changes = this.convertValues(source["changes"], Change);
	        this.added = source["added"];
	        this.removed = source["removed"];
	        this.changed = source["changed"];
	        this.createdAt = source["createdAt"];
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

}

