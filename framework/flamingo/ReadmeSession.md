# Flamingo Sessions

### General session usage

Session handling in Flamingo is done by the `web.Session` struct. You can get the current session by just
request `*web.Session` in your `Inject()` function.

The inner handling is done by a `gorilla.Session` object.

Sessions have a `Values` map of type `map[string]interface{}`, which can be used to store arbitrary data.

However, it is important to know that underlying `gob` is used, so it might be necessary to register
your custom types via `gob.Register(MyStruct{})` in your module's `Configure` method if you
want to make sure it is properly persisted.

Persistence is done automatically if you use `Values`.

#### Session Configuration

Flamingo expects a `session.Store` dingo binding, this is currently handled via the `flamingo.session.backend` config parameter.
Flamingo comes with 3 implementations for sessions: `redis`, `file` and `memory`. 

##### memory
Stores the sessions in memory only. 
There is no persistence across application restarts. 
This option should only be used for testing or local development.

##### file
Stores the sessions in the directory specified by the `flamingo.session.file` parameter (default is `/sessions`).
The files will be persisted across application restarts. 

##### redis
Stores the session in an external instance of Redis-compatible cache ([Redis](https://redis.io/), [Valkey](https://valkey.io)). 
Use the following parameters to configure the connection to redis. 

```yaml
flamingo.session.redis.url: redis://my-user:my-secret-password@my-redis/0    # full URL (can be used instead of host, username, password, database)
flamingo.session.redis.host: my-redis                                 # hostname
flamingo.session.redis.username: my-user                              # username
flamingo.session.redis.password: my-secret-password                   # password
flamingo.session.redis.database: 0                                    # database
flamingo.session.redis.idle.connections: 10                           # maximum number of idle connections
flamingo.session.redis.tls: true                                      # enable tls for connections
flamingo.session.redis.clusterMode: false                             # for redis servers running in cluster mode
flamingo.session.redis.timeout: 5s                                    # timeout for establishing the connection (as time.Duration string)
flamingo.session.redis.keyPrefix: "my-session-key-prefix:"            # optional: prefix to be used for session keys
```

##### custom

You can create your own session backend by implementing the gorilla `sessions.Store` interface.
There is a list of existing implementation in the [gorilla/sessions repository](https://github.com/gorilla/sessions/#store-implementations).

You may define a custom session store backend using either of two ways:

##### Replacing `flamingo.SessionModule`

To use them, just replace the default `flamingo.SessionModule` and bind your implementation to the `session.Store` interface via dingo.

##### Providing Completely Custom Session Backend

In case you for example run into the issue that you are using a different flamingo module that depends on the builtin `flamingo.SessionModule` and you do not want to replace this other module too, there is an alternative: 
You can define your own custom session store backend that conforms with the `flamingo.CustomSessionBackend` interface and then bind it to it like in `injector.Bind(new(flamingo.CustomSessionBackend)).To(new(CustomStoreBackend))`.

If you want to supply a health check for your custom session backend, you can bind it to the key `session` on your own by either using the `.To` or the `.ToInstance` methods. For example:

```go
    injector.BindMap(new(healthcheck.Status), "session").To(new(db.Health))
```

#### Save mode

`flamingo.session.saveMode` decides what is written to the session store after a request:

| Mode               | Saved                                                               |
|--------------------|---------------------------------------------------------------------|
| `Always` (default) | the whole session, after every request                              |
| `OnWrite`          | the keys the request changed with `Store`, `Delete` or flash messages |
| `OnRead`           | the keys the request changed or read                                |

A new session, and one cleared with `ClearAll`, is saved whole in every mode.

With `Always`, requests that use one session at the same time can undo each other. Each saves the
session as it loaded and changed it, so the one that finishes last wins, even if it only read.

`OnWrite` and `OnRead` merge only the listed keys into the stored session, so changes to different
keys are kept. This is not a lock: requests that change the same key, or save at the same moment,
can still lose a change. `OnRead` also writes back keys that were only read, which can undo another
request's change to them.

With `OnWrite` and `OnRead`, a request that saves nothing does not extend the session's lifetime.
With `OnWrite`, a value changed in place after `Load` is only saved if you `Store` it again.

To merge, `OnWrite` and `OnRead` load the session again by its ID. With a custom backend this only
works if the cookie value is the plain session ID.

### Authentication

Flamingo's [`core/auth`](../3. Core Modules/OAuth.md) module provides basic OpenID connect authentication.

Given that the module is used in your project (that means registered) you can inject
the `application.AuthManager` in your controller, and use that to retrieve
User information from the context.

Please note: the auth package needs a proper session backend like redis, the cookie
backend does not provide enough space for jwt tokens.

```go
import (
	"context"

	"flamingo.me/flamingo/v3/core/auth/application"
	"flamingo.me/flamingo/v3/framework/web"
)

type Controller struct {
	authManager *application.AuthManager
	userService application.UserServiceInterface
	session     *web.Session
}

// Inject dependencies
func (c *Controller) Inject(
	authManager *application.AuthManager,
	userService application.UserServiceInterface,
	session *web.Session,
) *Controller {
	c.authManager = authManager
	c.userService = userService
	c.session = session

	return c
}

func (c *Controller) Get(ctx context.Context, r *web.Request) web.Result {
	token, err := c.authManager.IDToken(ctx, c.session)
	// ...
	user := c.userService.GetUser(ctx, c.session)

	/*
	 * client is of type http.Client, and provides
	 * a basic http client functionality.
	 * If the context belongs to a logged in user
	 * then all requests done via this client will have
	 * automatically the current OAuth2 Access Token assigned
	 */
	client, err := c.authManager.HTTPClient(ctx, c.session)
}

```
