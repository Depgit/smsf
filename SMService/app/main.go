package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	db "ViNGC/common/dbdriver"
	"ViNGC/common/env"
	"ViNGC/common/log"
	"ViNGC/common/pki"
	cfgmodel "ViNGC/common/rest/NFConfiguration/models"
	OAuth2Validate "ViNGC/common/rest/oauth2/validation"

	"github.com/gorilla/mux"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

var Server *http.Server

var (
	gExitChan  = make(chan error)
	gServerCfg = HTTPConfig{
		addr: ":8080", sslAddr: ":10443",

		ReadTimeout:       getIntWoErr("HTTP_READ_TIMEOUT", 10),
		ReadHeaderTimeout: getIntWoErr("HTTP_READ_HEADER_TIMEOUT", 10),
		WriteTimeout:      getIntWoErr("HTTP_WRITE_TIMEOUT", 10),
		IdleTimeout:       getIntWoErr("HTTP_IDLE_TIMEOUT", 10),
		MaxHeaderBytes:    getIntWoErr("HTTP_MAX_HEADER_BYTES ", http.DefaultMaxHeaderBytes),
	}

	ValidateOAuthReq = env.GetString("OAUTH2_SUPPORT", "NO")

	EnableDefPlugin string

	EnableCustPlugin string

	EnableLoggerPlugin string
)

const (
	trueStr = "true"
)

func getString2Bool(name string) (isOK bool) {
	return strings.EqualFold(name, "true") || strings.EqualFold(name, "yes")
}

func getIntWoErr(envName string, defVal int) (val int) {
	val, _ = env.GetInt(envName, defVal)
	return
}

func ChangeServerConfig(serviceName string, httpCfg cfgmodel.ServiceHTTPConfig) {

	if strings.Contains(serviceName, ":") {
		ipPort := strings.Split(serviceName, ":")
		if len(ipPort) == 2 {
			port, _ := strconv.Atoi(ipPort[1])
			if port != 0 {
				if nil == net.ParseIP(ipPort[0]) {
					gServerCfg.addr = fmt.Sprintf(":%v", port)
					gServerCfg.sslAddr = fmt.Sprintf(":%v", port)

				} else {
					gServerCfg.addr = fmt.Sprintf("%v:%v", ipPort[0], port)
					gServerCfg.sslAddr = fmt.Sprintf("%v:%v", ipPort[0], port)
				}
			}
		}
	}
	gServerCfg.ReadTimeout = int(httpCfg.HTTPReadTimeOut)
	gServerCfg.WriteTimeout = int(httpCfg.HTTPWriteTimeOut)
	gServerCfg.IdleTimeout = int(httpCfg.HTTPIdleTimeOut)
}

type Route struct {
	Name        string
	Method      string
	Pattern     string
	HandlerFunc http.HandlerFunc
}

type HTTPConfig struct {
	addr string

	sslAddr string

	sslAddrStd string

	ReadTimeout int

	ReadHeaderTimeout int

	WriteTimeout int

	IdleTimeout int

	MaxHeaderBytes int
}

func NewRouter(domainRoutes []Route) *mux.Router {
	router := mux.NewRouter().StrictSlash(true)
	for _, route := range domainRoutes {
		var handler http.Handler = route.HandlerFunc
		if ValidateOAuthReq == "YES" {
			handler = OAuth2ReqValidatePlugin(handler)
		}
		if EnableCustPlugin == trueStr {
			handler = CustomRequestPlugin(handler)
		}
		if EnableDefPlugin == trueStr {
			handler = DefaultRequestPlugin(handler)
		}
		if EnableLoggerPlugin == trueStr {
			handler = RequestLogger(handler, route.Name)
		}
		if EnableDefPlugin == trueStr {
			handler = DefaultResponsePlugin(handler)
		}
		if EnableCustPlugin == trueStr {
			handler = CustomResponsePlugin(handler)
		}
		if EnableLoggerPlugin == trueStr {
			handler = ResponseLogger(handler)
		}

		router.
			Methods(route.Method).
			Path(route.Pattern).
			Name(route.Name).
			Handler(handler)
	}

	return router
}

func OAuth2ReqValidatePlugin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		var err error
		validateReq := IsOAuth2VlddReqd(req)
		if validateReq == true {
			err = OAuth2Validate.OAuth2ReqValidate(resp, req)
		}
		if err == nil {
			next.ServeHTTP(resp, req)
		} else {
			HandleOAuth2Stats(req)
		}
	})

}

func StartDomainServer(config cfgmodel.DomainProfileConfig, router *mux.Router) (server *http.Server) {
	var err error
	h2s := &http2.Server{IdleTimeout: time.Duration(gServerCfg.IdleTimeout) * time.Second}
	server = &http.Server{
		Handler:           h2c.NewHandler(router, h2s),
		ReadTimeout:       time.Duration(gServerCfg.ReadTimeout) * time.Second,
		ReadHeaderTimeout: time.Duration(gServerCfg.ReadHeaderTimeout) * time.Second,
		WriteTimeout:      time.Duration(gServerCfg.WriteTimeout) * time.Second,
		IdleTimeout:       time.Duration(gServerCfg.IdleTimeout) * time.Second,
		MaxHeaderBytes:    gServerCfg.MaxHeaderBytes,
	}
	addrArr := db.SplitStringAtLastOccurence(gServerCfg.addr, ":")
	var port string
	log.Info(log.FUNCTIONAL, "", "", "addrArr : %v, domain : %v", addrArr, config.Domain)
	if config.Domain == string(pki.DomainOAM) {
		if len(addrArr) == 2 {
			port = addrArr[1]
		}
	} else if config.Domain == string(pki.DomainSBI) {
		addrInt, _ := strconv.Atoi(addrArr[1])
		addrInt += 1
		port = strconv.Itoa(addrInt)
	}

	log.Info(log.FUNCTIONAL, "", "", "config dom Port : %v", port)

	if len(addrArr) == 2 {
		server.Addr = addrArr[0] + ":" + port
	} else {
		server.Addr = ":" + port
	}

	go func() {
		if config.ProtocolScheme == "false" {
			err = server.ListenAndServe()
			gExitChan <- err
		} else {

			err = pki.SetTLSConfig(server)
			if err != nil {
				gExitChan <- err
			}
			err = server.ListenAndServeTLS("", "")
			gExitChan <- err
		}
		if err != http.ErrServerClosed {
			log.Error(log.CONFIGURATIONAL, 0, 0, "%v-Server down: %v", config.ProtocolScheme, err)
		}
	}()
	time.Sleep(1 * time.Second)
	return server
}

func main() {
	defer db.CheckAndRecover()

	sbiRouter := NewRouter(sbiRoutes)

	oamRouter := NewRouter(oamRoutes)

	domMan := cfgmodel.DomainManager{}
	domMan.DomainConfigs = make([]cfgmodel.DomainProfileConfig, 2)
	domMan.DomainConfigs[0] = cfgmodel.DomainProfileConfig{Domain: string(pki.DomainOAM),
		ProtocolScheme: env.GetString("OAM_DOMAIN_TLS_ENABLED", "false")}
	domMan.DomainConfigs[1] = cfgmodel.DomainProfileConfig{Domain: string(pki.DomainSBI),
		ProtocolScheme: env.GetString("SBI_DOMAIN_TLS_ENABLED", "false")}
	for _, domConf := range domMan.DomainConfigs {

		if domConf.Domain == string(pki.DomainSBI) {
			log.Info(log.CONFIGURATIONAL, 0, 0, "Starting SBI service")
			Server = StartDomainServer(domConf, sbiRouter)

		} else if domConf.Domain == string(pki.DomainOAM) {

			log.Info(log.CONFIGURATIONAL, 0, 0, "Starting OAM service...")
			Server = StartDomainServer(domConf, oamRouter)
		}
	}

	go defaultSignalHandler()

	err := <-gExitChan
	log.Error(log.CONFIGURATIONAL, 0, 0, "Exiting main :: reason=%v", err)
}

func defaultSignalHandler() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt)

	sig := <-sigChan
	gExitChan <- fmt.Errorf("%+v signal", sig)
}
