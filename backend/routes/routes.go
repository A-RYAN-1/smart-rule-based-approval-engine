package routes

import (
	"context"

	"github.com/ankita-advitot/rule_based_approval_engine/app/auth"
	"github.com/ankita-advitot/rule_based_approval_engine/app/domain_service"
	"github.com/ankita-advitot/rule_based_approval_engine/app/escalation"
	"github.com/ankita-advitot/rule_based_approval_engine/app/expense_service"
	"github.com/ankita-advitot/rule_based_approval_engine/app/holidays"
	"github.com/ankita-advitot/rule_based_approval_engine/app/home"
	"github.com/ankita-advitot/rule_based_approval_engine/app/leave_service"
	"github.com/ankita-advitot/rule_based_approval_engine/app/my_requests"
	"github.com/ankita-advitot/rule_based_approval_engine/app/org"
	"github.com/ankita-advitot/rule_based_approval_engine/app/reports"
	"github.com/ankita-advitot/rule_based_approval_engine/app/rule_changes"
	"github.com/ankita-advitot/rule_based_approval_engine/app/rule_drafting"
	"github.com/ankita-advitot/rule_based_approval_engine/app/rule_dryrun"
	"github.com/ankita-advitot/rule_based_approval_engine/app/rules"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/middleware"
	"github.com/gin-gonic/gin"
)

func Register(
	ctx context.Context,
	router *gin.Engine,
	authService interfaces.AuthService,
	leaveService interfaces.LeaveService,
	expenseService interfaces.ExpenseService,
	leaveApprovalService interfaces.LeaveApprovalService,
	expenseApprovalService interfaces.ExpenseApprovalService,
	ruleService interfaces.RuleService,
	myRequestsService interfaces.MyRequestsService,
	holidayService interfaces.HolidayService,
	reportService interfaces.ReportService,
	balanceService interfaces.BalanceService,
	autoRejectService interfaces.AutoRejectService,
	discountService interfaces.DiscountService,
	discountApprovalService interfaces.DiscountApprovalService,
	ruleDraftHandler *rule_drafting.Handler,
	ruleDryRunHandler *rule_dryrun.Handler,
	ruleChangesHandler *rule_changes.Handler,
	orgHandler *org.Handler,
	homeHandler *home.Handler,
	escalationHandler *escalation.Handler,
	decisionsHandler *reports.DecisionsHandler,
	ledgerHandler *domain_service.LedgerHandler,
) {
	// Initialize handlers
	authHandler := auth.NewAuthHandler(ctx, authService)
	leaveHandler := leave_service.NewLeaveHandler(ctx, leaveService)
	leaveApprovalHandler := leave_service.NewLeaveApprovalHandler(ctx, leaveApprovalService)
	expenseHandler := expense_service.NewExpenseHandler(ctx, expenseService)
	expenseApprovalHandler := expense_service.NewExpenseApprovalHandler(ctx, expenseApprovalService)
	ruleHandler := rules.NewRuleHandler(ctx, ruleService)
	myRequestsHandler := my_requests.NewMyRequestsHandler(ctx, myRequestsService)
	holidayHandler := holidays.NewHolidayHandler(ctx, holidayService)
	reportHandler := reports.NewReportHandler(ctx, reportService)
	balanceHandler := domain_service.NewBalanceHandler(ctx, balanceService)
	discountHandler := domain_service.NewDiscountHandler(ctx, discountService)
	discountApprovalHandler := domain_service.NewDiscountApprovalHandler(ctx, discountApprovalService)

	// Public routes
	public := router.Group("/api")

	// Auth routes under /api/auth to match frontend's `/api/auth/login` (assuming standard axios baseURL setup)
	authGroup := public.Group("/auth")
	{
		authGroup.POST("/register", authHandler.Register)
		authGroup.POST("/login", authHandler.Login)
		authGroup.POST("/logout", authHandler.Logout) // Added logout
	}

	// Protected routes
	protected := router.Group("/api")
	protected.Use(middleware.JWTAuth())
	{
		// User Info
		protected.GET("/me", authHandler.GetMe)

		// Leave routes
		// Singular (keep for backward compat if needed, or just replace)
		protected.POST("/leave/apply", leaveHandler.ApplyLeave)

		// Plural (Frontend expects these)
		leaves := protected.Group("/leaves")
		{
			leaves.POST("/request", leaveHandler.ApplyLeave) // Alias for apply
			leaves.POST("/:id/cancel", leaveHandler.CancelLeave)
			leaves.GET("/my", myRequestsHandler.GetMyLeaves)
			leaves.GET("/working-days", leaveHandler.CountDays)

			// Approval routes
			leaves.GET("/pending", leaveApprovalHandler.GetPendingLeaves)
			leaves.POST("/:id/approve", leaveApprovalHandler.ApproveLeave)
			leaves.POST("/:id/reject", leaveApprovalHandler.RejectLeave)
		}

		// Expense routes
		expenses := protected.Group("/expenses")
		{
			expenses.POST("/request", expenseHandler.ApplyExpense)
			expenses.POST("/:id/cancel", expenseHandler.CancelExpense)
			expenses.GET("/my", myRequestsHandler.GetMyExpenses)

			expenses.GET("/pending", expenseApprovalHandler.GetPendingExpenses)
			expenses.POST("/:id/approve", expenseApprovalHandler.ApproveExpense)
			expenses.POST("/:id/reject", expenseApprovalHandler.RejectExpense)
		}

		// Discount routes
		discounts := protected.Group("/discounts")
		{
			discounts.POST("/request", discountHandler.ApplyDiscount)
			discounts.POST("/:id/cancel", discountHandler.CancelDiscount)
			discounts.GET("/my", myRequestsHandler.GetMyDiscounts)

			discounts.GET("/pending", discountApprovalHandler.GetPendingDiscounts)
			discounts.POST("/:id/approve", discountApprovalHandler.ApproveDiscount)
			discounts.POST("/:id/reject", discountApprovalHandler.RejectDiscount)
		}

		// Rule routes
		// Moved to admin group, but keeping aliases or just moving?
		// Issue #5: "Frontend calls /admin/rules"
		admin := protected.Group("/admin")
		{
			admin.GET("/rules/draft/status", ruleDraftHandler.Status)
			admin.POST("/rules/draft", ruleDraftHandler.Draft)
			admin.POST("/rules/dry-run", ruleDryRunHandler.DryRun)
			admin.GET("/rules/history", ruleChangesHandler.List)
			admin.POST("/rules", ruleHandler.CreateRule)
			admin.GET("/rules", ruleHandler.GetRules)
			admin.PUT("/rules/:id", ruleHandler.UpdateRule)
			admin.DELETE("/rules/:id", ruleHandler.DeleteRule)

			admin.GET("/escalation-limits", escalationHandler.Get)
			admin.PUT("/escalation-limits", escalationHandler.Put)

			admin.POST("/holidays", holidayHandler.AddHoliday)
			admin.GET("/holidays", holidayHandler.GetHolidays)
			admin.DELETE("/holidays/:id", holidayHandler.DeleteHoliday)

			// Admin Reports
			admin.GET("/reports/request-status-distribution", reportHandler.GetRequestStatusDistribution)
			admin.GET("/reports/requests-by-type", reportHandler.GetRequestsByType)
			admin.GET("/reports/decisions", decisionsHandler.Get)
		}

		// Company structure: departments, designations, employees, reporting tree
		orgHandler.Register(protected.Group("/org"))

		// Home screen cards for the signed-in role
		protected.GET("/home", homeHandler.Get)

		// My Requests routes (Legacy/General)
		protected.GET("/my-requests", myRequestsHandler.GetMyRequests)
		protected.GET("/my-requests/all", myRequestsHandler.GetMyAllRequests)
		protected.GET("/pending/all", myRequestsHandler.GetPendingAllRequests)

		// Report routes
		protected.GET("/reports/dashboard", reportHandler.GetDashboardSummary)

		// Balance routes
		protected.GET("/balances", balanceHandler.GetBalances)
		protected.GET("/balances/leave-ledger", ledgerHandler.GetLeaveLedger)
	}
}
