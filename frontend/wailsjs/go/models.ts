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

