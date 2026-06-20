package api

import (
	"net/http"

	httpSwagger "github.com/swaggo/http-swagger/v2"

	swaggerdocs "github.com/solo-io/customer360/docs"
)

// registerSwaggerRoutes adds Swagger UI and OpenAPI spec endpoints
func (s *Server) registerSwaggerRoutes() {
	if s.swaggerHost != "" {
		swaggerdocs.SwaggerInfo.Host = s.swaggerHost
	}
	if len(s.swaggerSchemes) > 0 {
		swaggerdocs.SwaggerInfo.Schemes = s.swaggerSchemes
	}

	// Swagger UI at /swagger/
	// The swagger.json is served by swaggo at /swagger/doc.json by default
	s.mux.HandleFunc("GET /swagger/", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
		httpSwagger.DocExpansion("list"),
		httpSwagger.DeepLinking(true),
		httpSwagger.PersistAuthorization(true),
	))

	// Redirect /swagger to /swagger/
	s.mux.HandleFunc("GET /swagger", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger/", http.StatusMovedPermanently)
	})

	s.logger.Info("Swagger UI available at /swagger/")
}
