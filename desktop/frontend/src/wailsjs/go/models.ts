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

