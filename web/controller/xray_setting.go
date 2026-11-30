package controller

import (
	"encoding/json"
	"fmt"
	"strconv"

	"x-ui/web/service"

	"github.com/gin-gonic/gin"
)

type XraySettingController struct {
	XraySettingService service.XraySettingService
	SettingService     service.SettingService
	InboundService     service.InboundService
	OutboundService    service.OutboundService
	XrayService        service.XrayService
	WarpService        service.WarpService
	RuleSetService     service.RuleSetService
}

func NewXraySettingController(g *gin.RouterGroup) *XraySettingController {
	a := &XraySettingController{}
	a.initRouter(g)
	return a
}

func (a *XraySettingController) initRouter(g *gin.RouterGroup) {
	g = g.Group("/xray")

	g.POST("/", a.getXraySetting)
	g.GET("/routingUsers", a.getRoutingUsers)
	g.POST("/routingUsers", a.getInboundRoutingUsers)
	g.GET("/routingIPSources", a.getRoutingIPSources)
	g.POST("/update", a.updateSetting)
	g.GET("/getXrayResult", a.getXrayResult)
	g.GET("/probeHistory", a.getProbeHistory)
	g.GET("/speedTest/catalog", a.speedTestCatalog)
	g.GET("/speedTest/status", a.speedTestStatus)
	g.POST("/speedTest/start", a.speedTestStart)
	g.POST("/speedTest/cancel", a.speedTestCancel)
	g.GET("/getDefaultJsonConfig", a.getDefaultXrayConfig)
	g.POST("/warp/:action", a.warp)
	g.GET("/getOutboundsTraffic", a.getOutboundsTraffic)
	g.POST("/resetOutboundsTraffic", a.resetOutboundsTraffic)
	g.POST("/blacklist/list", a.getManagedBlacklist)
	g.POST("/blacklist/remove", a.removeManagedBlacklist)
	g.POST("/blacklist/clear", a.clearManagedBlacklist)
	g.POST("/connection-policy/status", a.getXrayConnectionPolicy)
	g.POST("/connection-policy/apply", a.applyXrayConnectionPolicy)
	g.POST("/socket-policy/status", a.getXraySocketPolicy)
	g.POST("/socket-policy/apply", a.applyXraySocketPolicy)
	g.POST("/kernel/status", a.getKernelTuning)
	g.POST("/kernel/apply", a.applyKernelTuning)
	g.POST("/kernel/restore", a.restoreKernelTuning)
	g.GET("/ruleSet/apps", a.getRuleSetApps)
	g.GET("/ruleSet/customLists", a.getCustomRuleLists)
	g.POST("/ruleSet/customLists/save", a.saveCustomRuleList)
	g.POST("/ruleSet/customLists/delete", a.deleteCustomRuleList)
	g.GET("/ruleSet/sourceMap", a.getRouteRuleSources)
	g.POST("/ruleSet/sourceMap/save", a.saveRouteRuleSources)
	g.POST("/ruleSet/detectSources", a.detectCustomRuleSources)
	g.POST("/ruleSet/resolve", a.resolveRuleSet)
	g.POST("/ruleSet/resolveURL", a.resolveRuleSetURL)
	g.POST("/ruleSet/resolveURLs", a.resolveRuleSetURLs)
	g.POST("/ruleSet/resolveMany", a.resolveRuleSetMany)
}

func (a *XraySettingController) getRoutingUsers(c *gin.Context) {
	users, err := a.InboundService.GetRoutingUsers()
	jsonObj(c, users, err)
}

func (a *XraySettingController) getInboundRoutingUsers(c *gin.Context) {
	var tags []string
	if err := json.Unmarshal([]byte(c.PostForm("inboundTags")), &tags); err != nil {
		jsonObj(c, nil, err)
		return
	}
	if len(tags) == 0 {
		jsonObj(c, []string{}, nil)
		return
	}
	users, err := a.InboundService.GetRoutingUsers(tags...)
	jsonObj(c, users, err)
}

func (a *XraySettingController) getRoutingIPSources(c *gin.Context) {
	sources, err := service.RoutingIPSources()
	jsonObj(c, sources, err)
}

func (a *XraySettingController) getXraySetting(c *gin.Context) {
	xraySetting, err := a.SettingService.GetXrayConfigTemplate()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.settings.toasts.getSettings"), err)
		return
	}
	inboundTags, err := a.InboundService.GetInboundTags()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.settings.toasts.getSettings"), err)
		return
	}
	xrayResponse := "{ \"xraySetting\": " + xraySetting + ", \"inboundTags\": " + inboundTags + " }"
	jsonObj(c, xrayResponse, nil)
}

func (a *XraySettingController) updateSetting(c *gin.Context) {
	xraySetting := c.PostForm("xraySetting")
	oldSetting, oldErr := a.SettingService.GetXrayConfigTemplate()
	if oldErr != nil {
		jsonMsg(c, "读取旧 Xray 配置失败，未保存新配置", oldErr)
		return
	}

	if err := a.XraySettingService.SaveXraySetting(xraySetting); err != nil {
		jsonMsg(c, "Xray 配置校验失败，未保存", err)
		return
	}

	if err := a.XrayService.RestartXray(true); err != nil {
		rollbackErr := a.XraySettingService.SaveXraySetting(oldSetting)
		if rollbackErr == nil {
			rollbackErr = a.XrayService.RestartXray(true)
		}
		if rollbackErr != nil {
			jsonMsg(c, "新 Xray 配置启动失败；自动回滚也失败，请立即检查 Xray 日志", fmt.Errorf("新配置错误: %v；回滚错误: %v", err, rollbackErr))
			return
		}
		jsonMsg(c, "新 Xray 配置启动失败，已自动恢复旧配置", err)
		return
	}

	jsonMsg(c, "Xray 配置已保存并自动重载，路由规则已生效", nil)
}

func (a *XraySettingController) getDefaultXrayConfig(c *gin.Context) {
	defaultJsonConfig, err := a.SettingService.GetDefaultXrayConfig()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.settings.toasts.getSettings"), err)
		return
	}
	jsonObj(c, defaultJsonConfig, nil)
}

func (a *XraySettingController) getXrayResult(c *gin.Context) {
	jsonObj(c, a.XrayService.GetXrayResult(), nil)
}

func (a *XraySettingController) warp(c *gin.Context) {
	action := c.Param("action")
	var resp string
	var err error
	switch action {
	case "data":
		resp, err = a.WarpService.GetWarpData()
	case "del":
		err = a.WarpService.DelWarpData()
	case "config":
		resp, err = a.WarpService.GetWarpConfig()
	case "reg":
		skey := c.PostForm("privateKey")
		pkey := c.PostForm("publicKey")
		resp, err = a.WarpService.RegWarp(skey, pkey)
	case "license":
		license := c.PostForm("license")
		resp, err = a.WarpService.SetWarpLicense(license)
	}

	jsonObj(c, resp, err)
}

func (a *XraySettingController) getOutboundsTraffic(c *gin.Context) {
	outboundsTraffic, err := a.OutboundService.GetOutboundsTraffic()
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.settings.toasts.getOutboundTrafficError"), err)
		return
	}
	jsonObj(c, outboundsTraffic, nil)
}

func (a *XraySettingController) resetOutboundsTraffic(c *gin.Context) {
	tag := c.PostForm("tag")
	err := a.OutboundService.ResetOutboundTraffic(tag)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.settings.toasts.resetOutboundTrafficError"), err)
		return
	}
	jsonObj(c, "", nil)
}

type managedBlacklistRemoveForm struct {
	ID int `json:"id" form:"id"`
}

type managedBlacklistClearForm struct {
	Kind string `json:"kind" form:"kind"`
}

func (a *XraySettingController) getManagedBlacklist(c *gin.Context) {
	svc := &service.ManagedBlacklistService{}
	rows, err := svc.List()
	jsonObj(c, rows, err)
}

func (a *XraySettingController) removeManagedBlacklist(c *gin.Context) {
	form := &managedBlacklistRemoveForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "黑名单参数无效", err)
		return
	}
	svc := &service.ManagedBlacklistService{}
	err := svc.RemoveByID(form.ID)
	jsonObj(c, map[string]any{"removed": err == nil}, err)
}

func (a *XraySettingController) clearManagedBlacklist(c *gin.Context) {
	form := &managedBlacklistClearForm{}
	_ = c.ShouldBind(form)
	svc := &service.ManagedBlacklistService{}
	err := svc.Clear(form.Kind)
	jsonObj(c, map[string]any{"cleared": err == nil}, err)
}

func (a *XraySettingController) getXrayConnectionPolicy(c *gin.Context) {
	template, err := a.SettingService.GetXrayConfigTemplate()
	if err != nil {
		jsonMsg(c, "读取 Xray 连接策略失败", err)
		return
	}
	policy, err := service.GetXrayConnectionPolicy(template)
	jsonObj(c, policy, err)
}

func (a *XraySettingController) applyXrayConnectionPolicy(c *gin.Context) {
	form := &service.XrayConnectionPolicy{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "Xray 连接策略参数无效", err)
		return
	}
	oldSetting, err := a.SettingService.GetXrayConfigTemplate()
	if err != nil {
		jsonMsg(c, "读取旧 Xray 配置失败，未保存", err)
		return
	}
	newSetting, err := service.UpdateXrayConnectionPolicyTemplate(oldSetting, *form)
	if err != nil {
		jsonMsg(c, "Xray 连接策略无效", err)
		return
	}
	if err := a.XraySettingService.SaveXraySetting(newSetting); err != nil {
		jsonMsg(c, "Xray 配置校验失败，未保存", err)
		return
	}
	if err := a.XrayService.RestartXray(true); err != nil {
		rollbackErr := a.XraySettingService.SaveXraySetting(oldSetting)
		if rollbackErr == nil {
			rollbackErr = a.XrayService.RestartXray(true)
		}
		if rollbackErr != nil {
			jsonMsg(c, "Xray 新策略启动失败；自动回滚也失败", fmt.Errorf("新策略错误: %v；回滚错误: %v", err, rollbackErr))
			return
		}
		jsonMsg(c, "Xray 新策略启动失败，已恢复旧配置", err)
		return
	}
	applied, err := service.GetXrayConnectionPolicy(newSetting)
	jsonObj(c, applied, err)
}

func (a *XraySettingController) getXraySocketPolicy(c *gin.Context) {
	jsonObj(c, service.GetXraySocketPolicyStatus(), nil)
}

func (a *XraySettingController) applyXraySocketPolicy(c *gin.Context) {
	form := &service.XraySocketPolicy{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "Xray Socket 参数无效", err)
		return
	}
	oldStatus := service.GetXraySocketPolicyStatus()
	if err := service.SaveXraySocketPolicy(*form); err != nil {
		jsonMsg(c, "Xray Socket 参数校验失败，未保存", err)
		return
	}
	if err := a.XrayService.RestartXray(true); err != nil {
		rollbackErr := service.SaveXraySocketPolicy(oldStatus.XraySocketPolicy)
		if rollbackErr == nil {
			rollbackErr = a.XrayService.RestartXray(true)
		}
		if rollbackErr != nil {
			jsonMsg(c, "Xray Socket 新设置启动失败；自动回滚也失败", fmt.Errorf("新设置错误: %v；回滚错误: %v", err, rollbackErr))
			return
		}
		jsonMsg(c, "Xray Socket 新设置启动失败，已恢复旧设置", err)
		return
	}
	jsonObj(c, service.GetXraySocketPolicyStatus(), nil)
}

func (a *XraySettingController) getKernelTuning(c *gin.Context) {
	svc := &service.KernelTuningService{}
	status, err := svc.Status()
	jsonObj(c, status, err)
}

func (a *XraySettingController) applyKernelTuning(c *gin.Context) {
	form := &service.KernelTuningApplyOptions{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "内核参数格式无效", err)
		return
	}
	svc := &service.KernelTuningService{}
	status, err := svc.Apply(*form)
	jsonObj(c, status, err)
}

func (a *XraySettingController) restoreKernelTuning(c *gin.Context) {
	svc := &service.KernelTuningService{}
	status, err := svc.RestoreOriginal()
	jsonObj(c, status, err)
}

type ruleSetResolveForm struct {
	Path string `json:"path" form:"path"`
}

type ruleSetResolveURLForm struct {
	URL string `json:"url" form:"url"`
}

type ruleSetResolveManyForm struct {
	Paths []string `json:"paths" form:"paths"`
}

type ruleSetResolveURLsForm struct {
	URLs []string `json:"urls" form:"urls"`
}

type customRuleListDeleteForm struct {
	ID string `json:"id" form:"id"`
}

type routeRuleSourcesSaveForm struct {
	Sources map[string][]string `json:"sources" form:"sources"`
}

type customRuleSourceDetectForm struct {
	Domains []string `json:"domains" form:"domains"`
	IPs     []string `json:"ips" form:"ips"`
}

func (a *XraySettingController) getRouteRuleSources(c *gin.Context) {
	result, err := a.RuleSetService.RouteRuleSources()
	jsonObj(c, result, err)
}

func (a *XraySettingController) saveRouteRuleSources(c *gin.Context) {
	form := &routeRuleSourcesSaveForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "路由来源映射参数无效", err)
		return
	}
	err := a.RuleSetService.SaveRouteRuleSources(form.Sources)
	jsonObj(c, map[string]any{"saved": err == nil}, err)
}

func (a *XraySettingController) detectCustomRuleSources(c *gin.Context) {
	form := &customRuleSourceDetectForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "历史路由来源识别参数无效", err)
		return
	}
	result, err := a.RuleSetService.DetectCustomRuleSources(form.Domains, form.IPs)
	jsonObj(c, result, err)
}

func (a *XraySettingController) getCustomRuleLists(c *gin.Context) {
	items, err := a.RuleSetService.CustomLists()
	jsonObj(c, items, err)
}

func (a *XraySettingController) saveCustomRuleList(c *gin.Context) {
	form := &service.CustomRuleList{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "自定义 List 参数无效", err)
		return
	}
	item, err := a.RuleSetService.SaveCustomList(*form)
	jsonObj(c, item, err)
}

func (a *XraySettingController) deleteCustomRuleList(c *gin.Context) {
	form := &customRuleListDeleteForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "自定义 List 参数无效", err)
		return
	}
	err := a.RuleSetService.DeleteCustomList(form.ID)
	jsonObj(c, map[string]any{"deleted": err == nil}, err)
}

func (a *XraySettingController) getRuleSetApps(c *gin.Context) {
	force := c.Query("refresh") == "1" || c.Query("refresh") == "true"
	apps, err := a.RuleSetService.Apps(force)
	jsonObj(c, apps, err)
}

func (a *XraySettingController) resolveRuleSet(c *gin.Context) {
	form := &ruleSetResolveForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "第三方规则参数无效", err)
		return
	}
	result, err := a.RuleSetService.Resolve(form.Path)
	jsonObj(c, result, err)
}

func (a *XraySettingController) resolveRuleSetURL(c *gin.Context) {
	form := &ruleSetResolveURLForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "自定义 List 地址参数无效", err)
		return
	}
	result, err := a.RuleSetService.ResolveURL(form.URL)
	jsonObj(c, result, err)
}

func (a *XraySettingController) resolveRuleSetURLs(c *gin.Context) {
	form := &ruleSetResolveURLsForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "自定义标签 List 参数无效", err)
		return
	}
	result, err := a.RuleSetService.ResolveURLs(form.URLs)
	jsonObj(c, result, err)
}

func (a *XraySettingController) resolveRuleSetMany(c *gin.Context) {
	form := &ruleSetResolveManyForm{}
	if err := c.ShouldBind(form); err != nil {
		jsonMsg(c, "第三方分类规则参数无效", err)
		return
	}
	result, err := a.RuleSetService.ResolveMany(form.Paths)
	jsonObj(c, result, err)
}

func (a *XraySettingController) getProbeHistory(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		jsonObj(c, nil, fmt.Errorf("invalid history page"))
		return
	}
	result, err := service.QueryProbeHistory(c.Query("strategy"), c.Query("outbound"), page)
	jsonObj(c, result, err)
}
