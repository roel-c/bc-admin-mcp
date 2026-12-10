package b2b

import (
	"context"
	"encoding/json"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
)

// Compile-time check that *bigcommerce.B2BClient satisfies B2BCompanyAPI.
var _ B2BCompanyAPI = (*bigcommerce.B2BClient)(nil)

// B2BCompanyAPI defines the B2B Edition client methods used by Phase B1
// tool handlers (companies, users, addresses).
type B2BCompanyAPI interface {
	// Companies
	ListB2BCompanies(ctx context.Context, params string) ([]bigcommerce.B2BCompany, error)
	GetB2BCompany(ctx context.Context, companyID int) (*bigcommerce.B2BCompany, error)
	CreateB2BCompany(ctx context.Context, payload bigcommerce.B2BCompanyCreate) (*bigcommerce.B2BCompany, error)
	BulkCreateB2BCompanies(ctx context.Context, payloads []bigcommerce.B2BCompanyCreate) ([]int, error)
	BulkUpdateB2BCompanies(ctx context.Context, items []bigcommerce.B2BCompanyBulkUpdateItem) (any, error)
	UpdateB2BCompany(ctx context.Context, companyID int, payload bigcommerce.B2BCompanyUpdate) (*bigcommerce.B2BCompany, error)
	SetB2BCompanyStatus(ctx context.Context, companyID int, action string) (*bigcommerce.B2BCompany, error)
	DeleteB2BCompany(ctx context.Context, companyID int) error
	ListB2BCompanyExtraFields(ctx context.Context, params string) ([]bigcommerce.B2BExtraFieldDef, error)
	UpdateB2BCompanyCatalog(ctx context.Context, companyID int, catalogID string) error
	ListB2BCompanyAttachments(ctx context.Context, companyID int) ([]bigcommerce.B2BAttachment, error)
	AddB2BCompanyAttachment(ctx context.Context, companyID int, fileName string, data []byte) (*bigcommerce.B2BAttachment, error)
	DeleteB2BCompanyAttachment(ctx context.Context, companyID int, attachmentID string) error
	// Users
	ListB2BUsers(ctx context.Context, params string) ([]bigcommerce.B2BUser, error)
	GetB2BUser(ctx context.Context, userID int) (*bigcommerce.B2BUser, error)
	GetB2BUserByCustomerID(ctx context.Context, customerID int) (*bigcommerce.B2BUser, error)
	CreateB2BUser(ctx context.Context, payload bigcommerce.B2BUserCreate) (*bigcommerce.B2BUser, error)
	BulkCreateB2BUsers(ctx context.Context, payloads []bigcommerce.B2BUserCreate) ([]bigcommerce.B2BNewUserID, error)
	UpdateB2BUser(ctx context.Context, userID int, payload bigcommerce.B2BUserUpdate) (*bigcommerce.B2BUser, error)
	DeleteB2BUser(ctx context.Context, userID int) error
	ListB2BUserExtraFields(ctx context.Context, params string) ([]bigcommerce.B2BExtraFieldDef, error)
	// Roles & permissions
	ListB2BRoles(ctx context.Context, params string) ([]bigcommerce.B2BRole, error)
	GetB2BRole(ctx context.Context, roleID int) (*bigcommerce.B2BRole, error)
	CreateB2BRole(ctx context.Context, payload bigcommerce.B2BRoleCreate) (*bigcommerce.B2BRole, error)
	UpdateB2BRole(ctx context.Context, roleID int, payload bigcommerce.B2BRoleCreate) (*bigcommerce.B2BRole, error)
	DeleteB2BRole(ctx context.Context, roleID int) error
	ListB2BPermissions(ctx context.Context, params string) ([]bigcommerce.B2BPermission, error)
	CreateB2BPermission(ctx context.Context, payload bigcommerce.B2BPermissionCreate) (*bigcommerce.B2BPermission, error)
	UpdateB2BPermission(ctx context.Context, permissionID int, payload bigcommerce.B2BPermissionCreate) (*bigcommerce.B2BPermission, error)
	DeleteB2BPermission(ctx context.Context, permissionID int) error
	// Account hierarchies
	ListB2BCompanySubsidiaries(ctx context.Context, companyID int, params string) ([]bigcommerce.B2BHierarchyNode, error)
	ListB2BCompanyHierarchy(ctx context.Context, companyID int, params string) ([]bigcommerce.B2BHierarchyNode, error)
	AttachB2BCompanyParent(ctx context.Context, companyID, parentCompanyID int) error
	DeleteB2BCompanySubsidiary(ctx context.Context, companyID, childCompanyID int) error
	// Channels
	ListB2BChannels(ctx context.Context) ([]bigcommerce.B2BChannel, error)
	GetB2BChannel(ctx context.Context, channelID int) (*bigcommerce.B2BChannel, error)
	// Orders
	GetB2BOrder(ctx context.Context, bcOrderID int) (map[string]any, error)
	UpdateB2BOrder(ctx context.Context, bcOrderID int, payload bigcommerce.B2BOrderUpdate) (map[string]any, error)
	AssignCustomerOrdersToCompany(ctx context.Context, customerID int) error
	ReassignOrdersToCompany(ctx context.Context, customerID, bcGroupID int) error
	ListB2BOrderExtraFields(ctx context.Context, params string) ([]bigcommerce.B2BExtraFieldDef, error)
	ListB2BOrders(ctx context.Context, p bigcommerce.B2BOrderListParams) (*bigcommerce.B2BOrderPage, error)
	// Invoices & receipts (read-only)
	ListB2BInvoices(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BInvoice(ctx context.Context, invoiceID string) (map[string]any, error)
	DownloadB2BInvoicePDF(ctx context.Context, invoiceID string) (map[string]any, error)
	ListB2BInvoiceExtraFields(ctx context.Context, params string) ([]bigcommerce.B2BExtraFieldDef, error)
	ListB2BReceipts(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BReceipt(ctx context.Context, receiptID string) (map[string]any, error)
	ListB2BReceiptLines(ctx context.Context, params string) ([]map[string]any, error)
	ListB2BLinesOfReceipt(ctx context.Context, receiptID, params string) ([]map[string]any, error)
	GetB2BReceiptLine(ctx context.Context, receiptID, lineID string) (map[string]any, error)
	// Quotes
	ListB2BQuotes(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BQuote(ctx context.Context, quoteID int) (map[string]any, error)
	CreateB2BQuote(ctx context.Context, body map[string]any) (map[string]any, error)
	UpdateB2BQuote(ctx context.Context, quoteID int, body map[string]any) (map[string]any, error)
	DeleteB2BQuote(ctx context.Context, quoteID int) error
	GenerateB2BQuoteCheckout(ctx context.Context, quoteID int) (map[string]any, error)
	AssignB2BQuoteToOrder(ctx context.Context, quoteID, orderID int) error
	ExportB2BQuotePDF(ctx context.Context, quoteID int, currency map[string]any) (map[string]any, error)
	ListB2BQuoteShippingRates(ctx context.Context, quoteID int) ([]map[string]any, error)
	SelectB2BQuoteShippingRate(ctx context.Context, quoteID int, shippingMethodID, customName string, customCost float64, hasCustomCost bool) (map[string]any, error)
	RemoveB2BQuoteShippingRate(ctx context.Context, quoteID int) error
	ListB2BQuoteCustomShippingMethods(ctx context.Context) ([]map[string]any, error)
	ListB2BQuoteExtraFields(ctx context.Context, params string) ([]bigcommerce.B2BExtraFieldDef, error)
	SendB2BQuoteEmail(ctx context.Context, req bigcommerce.B2BQuoteEmail) error
	// Payments, credit, and net terms (read-only)
	ListB2BPaymentMethods(ctx context.Context) ([]bigcommerce.B2BPaymentMethod, error)
	ListB2BCompanyPaymentMethods(ctx context.Context, companyID int) ([]bigcommerce.B2BCompanyPaymentMethod, error)
	ListB2BActivePaymentMethods(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BCompanyCredit(ctx context.Context, companyID int) (*bigcommerce.B2BCompanyCredit, error)
	GetB2BCompanyPaymentTerms(ctx context.Context, companyID int) (*bigcommerce.B2BPaymentTerms, error)
	UpdateB2BCompanyPaymentMethods(ctx context.Context, companyID int, updates []bigcommerce.B2BCompanyPaymentMethodUpdate) error
	UpdateB2BCompanyCredit(ctx context.Context, companyID int, payload bigcommerce.B2BCompanyCredit) (*bigcommerce.B2BCompanyCredit, error)
	UpdateB2BCompanyPaymentTerms(ctx context.Context, companyID int, isEnabled bool, paymentTerms string) (*bigcommerce.B2BPaymentTerms, error)
	// Invoice writes
	CreateB2BInvoice(ctx context.Context, body map[string]any) (map[string]any, error)
	CreateB2BInvoiceFromOrder(ctx context.Context, orderID int) (map[string]any, error)
	UpdateB2BInvoice(ctx context.Context, invoiceID string, body map[string]any) (map[string]any, error)
	DeleteB2BInvoice(ctx context.Context, invoiceID string) error
	DeleteB2BReceipt(ctx context.Context, receiptID string) error
	DeleteB2BReceiptLine(ctx context.Context, receiptID, lineID string) error
	// Payment records (invoice-management payments group)
	ListB2BPaymentRecords(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BPaymentRecord(ctx context.Context, paymentID int) (map[string]any, error)
	ListB2BPaymentTransactions(ctx context.Context, paymentID int) ([]map[string]any, error)
	GetB2BPaymentOperations(ctx context.Context, paymentID int) (map[string]any, error)
	CreateB2BOfflinePayment(ctx context.Context, payload bigcommerce.B2BOfflinePaymentCreate) (map[string]any, error)
	UpdateB2BOfflinePayment(ctx context.Context, paymentID int, payload bigcommerce.B2BOfflinePaymentCreate) (map[string]any, error)
	PerformB2BPaymentOperation(ctx context.Context, paymentID int, operationCode string) (map[string]any, error)
	UpdateB2BPaymentProcessingStatus(ctx context.Context, paymentID int, processingStatus int) (map[string]any, error)
	DeleteB2BPayment(ctx context.Context, paymentID int) error
	// Sales staff
	ListB2BSalesStaff(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BSalesStaff(ctx context.Context, salesStaffID int) (map[string]any, error)
	UpdateB2BSalesStaffAssignments(ctx context.Context, salesStaffID int, assignments []bigcommerce.B2BSalesStaffAssignment) (map[string]any, error)
	// Super admins
	ListB2BSuperAdmins(ctx context.Context, params string) ([]map[string]any, error)
	ListB2BSuperAdminCompaniesOverview(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BSuperAdmin(ctx context.Context, superAdminID int) (map[string]any, error)
	CreateB2BSuperAdmin(ctx context.Context, payload bigcommerce.B2BSuperAdminCreate) (map[string]any, error)
	BulkCreateB2BSuperAdmins(ctx context.Context, payloads []bigcommerce.B2BSuperAdminCreate) (map[string]any, error)
	UpdateB2BSuperAdmin(ctx context.Context, superAdminID int, payload bigcommerce.B2BSuperAdminUpdate) (map[string]any, error)
	UpdateB2BSuperAdminCompanyAssignments(ctx context.Context, superAdminID int, assignments []bigcommerce.B2BSuperAdminCompanyAssignment) (map[string]any, error)
	GetB2BSuperAdminCompanies(ctx context.Context, superAdminID int, params string) ([]map[string]any, error)
	ListB2BCompanySuperAdmins(ctx context.Context, companyID int, params string) ([]map[string]any, error)
	UpdateB2BCompanySuperAdminAssignments(ctx context.Context, companyID int, assignments []bigcommerce.B2BCompanySuperAdminAssignment) (map[string]any, error)
	// Shopping lists
	ListB2BShoppingLists(ctx context.Context, params string) ([]map[string]any, error)
	GetB2BShoppingList(ctx context.Context, shoppingListID int, params string) (map[string]any, error)
	CreateB2BShoppingList(ctx context.Context, payload bigcommerce.B2BShoppingListCreate) (map[string]any, error)
	UpdateB2BShoppingList(ctx context.Context, shoppingListID int, payload bigcommerce.B2BShoppingListUpdate) (map[string]any, error)
	DeleteB2BShoppingList(ctx context.Context, shoppingListID, userID int) error
	DeleteB2BShoppingListItem(ctx context.Context, shoppingListID, itemID int) error
	// Addresses
	ListB2BAddresses(ctx context.Context, params string) ([]bigcommerce.B2BAddress, error)
	CreateB2BAddress(ctx context.Context, payload bigcommerce.B2BAddressCreate) (*bigcommerce.B2BAddress, error)
	UpdateB2BAddress(ctx context.Context, addressID int, payload bigcommerce.B2BAddressCreate) (*bigcommerce.B2BAddress, error)
	DeleteB2BAddress(ctx context.Context, addressID int) error
	BulkCreateB2BAddresses(ctx context.Context, items []bigcommerce.B2BAddressCreate) (any, error)
}

// Compile-time check that *bigcommerce.Client satisfies BCCustomerManager.
var _ BCCustomerManager = (*bigcommerce.Client)(nil)

// BCCustomerManager resolves and deletes core BigCommerce customer accounts.
// The B2B company delete flow uses it to clean up the BC customer records
// linked to a company's buyer-portal users, since deleting a B2B company on
// its own leaves those customer accounts orphaned in the store. Resolution is
// by email because the B2B user record's bcCustomerId is frequently 0 (e.g.
// for admins created through company-create).
type BCCustomerManager interface {
	SearchCustomers(ctx context.Context, params map[string]string) ([]bigcommerce.Customer, error)
	DeleteCustomers(ctx context.Context, ids []int) error
}

// Compile-time check that *bigcommerce.Client satisfies QuoteCheckoutAPI.
var _ QuoteCheckoutAPI = (*bigcommerce.Client)(nil)

// QuoteCheckoutAPI is the cart/checkout + order subset used by
// b2b/quotes/convert_to_order. It intentionally stops at order creation —
// invoice and payment remain separate stage tools.
type QuoteCheckoutAPI interface {
	GetCart(ctx context.Context, cartID string, includeRedirectURLs bool) (*bigcommerce.Cart, error)
	UpdateCart(ctx context.Context, cartID string, payload bigcommerce.CartUpdate) (*bigcommerce.Cart, error)
	SetBillingAddress(ctx context.Context, checkoutID string, addr bigcommerce.CheckoutAddressInput) (*bigcommerce.Checkout, error)
	AddConsignment(ctx context.Context, checkoutID string, consignment bigcommerce.CheckoutConsignmentInput) (*bigcommerce.Checkout, error)
	UpdateConsignment(ctx context.Context, checkoutID, consignID string, update bigcommerce.CheckoutConsignmentUpdate) (*bigcommerce.Checkout, error)
	ConvertCheckoutToOrder(ctx context.Context, checkoutID string) (*bigcommerce.CheckoutOrderResult, error)
	UpdateOrderStatus(ctx context.Context, orderID, statusID int) (*bigcommerce.Order, error)
	UpdateOrder(ctx context.Context, orderID int, payload json.RawMessage) (*bigcommerce.Order, error)
}
