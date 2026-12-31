package sqlite

// The upstream driver is retained only for test fixtures that need to create
// databases outside the connector's authorized driver.
import _ "github.com/glebarez/go-sqlite"
