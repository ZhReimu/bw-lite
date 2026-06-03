export namespace main {
	
	export class KeyInfo {
	    name: string;
	    fingerprint: string;
	    publicKey: string;
	    privateKey: string;
	    favorite: boolean;
	
	    static createFrom(source: any = {}) {
	        return new KeyInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fingerprint = source["fingerprint"];
	        this.publicKey = source["publicKey"];
	        this.privateKey = source["privateKey"];
	        this.favorite = source["favorite"];
	    }
	}
	export class AppState {
	    loggedIn: boolean;
	    locked: boolean;
	    remember: boolean;
	    socketPath: string;
	    keyCount: number;
	    keys: KeyInfo[];
	    serverURL?: string;
	    email?: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new AppState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.loggedIn = source["loggedIn"];
	        this.locked = source["locked"];
	        this.remember = source["remember"];
	        this.socketPath = source["socketPath"];
	        this.keyCount = source["keyCount"];
	        this.keys = this.convertValues(source["keys"], KeyInfo);
	        this.serverURL = source["serverURL"];
	        this.email = source["email"];
	        this.version = source["version"];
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
	
	export class LoginRequest {
	    serverURL: string;
	    email: string;
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new LoginRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverURL = source["serverURL"];
	        this.email = source["email"];
	        this.password = source["password"];
	    }
	}
	export class LoginResponse {
	    success: boolean;
	    error?: string;
	    needs2FA?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LoginResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.error = source["error"];
	        this.needs2FA = source["needs2FA"];
	    }
	}
	export class UnlockVaultRequest {
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new UnlockVaultRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.password = source["password"];
	    }
	}

}

