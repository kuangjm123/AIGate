export namespace hubclient {
	
	export class User {
	    id: string;
	    email: string;
	    name: string;
	    emailVerified: boolean;
	
	    static createFrom(source: any = {}) {
	        return new User(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.emailVerified = source["emailVerified"];
	    }
	}

}

export namespace main {
	
	export class AgentState {
	    configured: boolean;
	    mode: string;
	    edgeAddress: string;
	    configPath: string;
	    running: boolean;
	    activeProvider?: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configured = source["configured"];
	        this.mode = source["mode"];
	        this.edgeAddress = source["edgeAddress"];
	        this.configPath = source["configPath"];
	        this.running = source["running"];
	        this.activeProvider = source["activeProvider"];
	    }
	}
	export class AgentView {
	    id: string;
	    name: string;
	    detected: boolean;
	    configPath: string;
	    supported: boolean;
	    protocol?: string;
	    connected: boolean;
	    providerId?: string;
	    model?: string;
	    status: string;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.detected = source["detected"];
	        this.configPath = source["configPath"];
	        this.supported = source["supported"];
	        this.protocol = source["protocol"];
	        this.connected = source["connected"];
	        this.providerId = source["providerId"];
	        this.model = source["model"];
	        this.status = source["status"];
	        this.message = source["message"];
	    }
	}
	export class EdgeState {
	    running: boolean;
	    address: string;
	    activeProvider?: string;
	
	    static createFrom(source: any = {}) {
	        return new EdgeState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.address = source["address"];
	        this.activeProvider = source["activeProvider"];
	    }
	}
	export class ProviderView {
	    id: string;
	    name: string;
	    baseUrl: string;
	    protocol: string;
	    models: string[];
	    hasKey: boolean;
	    active: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProviderView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.baseUrl = source["baseUrl"];
	        this.protocol = source["protocol"];
	        this.models = source["models"];
	        this.hasKey = source["hasKey"];
	        this.active = source["active"];
	    }
	}
	export class SessionState {
	    loggedIn: boolean;
	    user?: hubclient.User;
	    restoreError?: string;
	
	    static createFrom(source: any = {}) {
	        return new SessionState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.loggedIn = source["loggedIn"];
	        this.user = this.convertValues(source["user"], hubclient.User);
	        this.restoreError = source["restoreError"];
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

