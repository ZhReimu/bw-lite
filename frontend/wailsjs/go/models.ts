export namespace keys {
        
        export class Accelerator {
            Key: string;
            Modifiers: string[];
        
            static createFrom(source: any = {}) {
                return new Accelerator(source);
            }
        
            constructor(source: any = {}) {
                if ('string' === typeof source) source = JSON.parse(source);
                this.Key = source["Key"];
                this.Modifiers = source["Modifiers"];
            }
        }

}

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

}

export namespace menu {
        
        export class MenuItem {
            Label: string;
            Role: number;
            Accelerator?: keys.Accelerator;
            Type: string;
            Disabled: boolean;
            Hidden: boolean;
            Checked: boolean;
            SubMenu?: Menu;
        
            static createFrom(source: any = {}) {
                return new MenuItem(source);
            }
        
            constructor(source: any = {}) {
                if ('string' === typeof source) source = JSON.parse(source);
                this.Label = source["Label"];
                this.Role = source["Role"];
                this.Accelerator = this.convertValues(source["Accelerator"], keys.Accelerator);
                this.Type = source["Type"];
                this.Disabled = source["Disabled"];
                this.Hidden = source["Hidden"];
                this.Checked = source["Checked"];
                this.SubMenu = this.convertValues(source["SubMenu"], Menu);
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
        export class Menu {
            Items: MenuItem[];
        
            static createFrom(source: any = {}) {
                return new Menu(source);
            }
        
            constructor(source: any = {}) {
                if ('string' === typeof source) source = JSON.parse(source);
                this.Items = this.convertValues(source["Items"], MenuItem);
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

